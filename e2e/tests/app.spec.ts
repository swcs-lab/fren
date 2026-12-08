import { expect, test } from "@playwright/test";
import fs from "node:fs";
import path from "node:path";

const root = path.resolve(__dirname, "../..");
const password = "12345678";

function images(prefix: string): string[] {
  return fs
    .readdirSync(path.join(root, "dataset"))
    .filter((f) => f.startsWith(prefix))
    .sort()
    .map((f) => path.join(root, "dataset", f));
}

test("alur penuh: login, enroll, training, playground, setting, swagger", async ({ page, request, baseURL }) => {
  const logs: string[] = [];
  page.on("console", (m) => logs.push(`${m.type()}: ${m.text()}`));
  page.on("pageerror", (e) => logs.push(`pageerror: ${e.message}`));

  try {
    await page.goto("/login");
    await expect(page.locator('link[rel="stylesheet"]')).toHaveAttribute("href", /\/static\/assets\/app\.css/);
    const css = await request.get(`${baseURL}/static/assets/app.css`);
    expect(css.headers()["content-type"]).toContain("text/css");
    await expect(page.locator('input[name="name"]')).toHaveCount(0);
    await expect(page.getByText("Forgot Password!")).toHaveCount(0);
    await expect(page.getByText("Sign Up")).toHaveCount(0);
    await expect(page.getByText("12345678")).toBeVisible();
    const status = await request.get(`${baseURL}/api/v1/auth/password-status`);
    expect(await status.json()).toEqual({ default_password: true });
    await page.fill('input[name="password"]', password);
    await page.click('button.login-submit');
    await expect(page).toHaveURL(/dashboard/);
    await expect(page.locator("h1")).toHaveText("Dashboard");
    await expect(page.getByText("Recognition analytics")).toBeVisible();

    // htmx navigation harus memindahkan active state di sidebar
    await page.click('a.nav-item[href="/dataset"]');
    await expect(page).toHaveURL(/\/dataset/);
    await expect(page.locator('a.nav-item[href="/dataset"]')).toHaveClass(/active/);

    // dark mode: toggle, persist setelah reload, lalu kembalikan ke light
    await page.click("#theme-toggle");
    await expect(page.locator("html")).toHaveClass(/dark/);
    await page.reload();
    await expect(page.locator("html")).toHaveClass(/dark/);
    await page.click("#theme-toggle");
    await expect(page.locator("html")).not.toHaveClass(/dark/);

    // kembali ke dashboard lewat htmx: chart harus di-init ulang
    await page.click('a.nav-item[href="/dashboard"]');
    await expect(page).toHaveURL(/\/dashboard/);
    await expect(page.locator("#vectors-chart")).toHaveAttribute("data-chart-ready", "1");

    // sudah login: /login harus redirect ke dashboard
    await page.goto("/login");
    await expect(page).toHaveURL(/dashboard/);

    // belum login: dashboard harus redirect ke login
    const anon = await page.context().browser()!.newContext();
    const anonPage = await anon.newPage();
    await anonPage.goto(`${baseURL}/dashboard`);
    await expect(anonPage).toHaveURL(/login/);
    await anon.close();
    const bodyClass = await page.locator("body").getAttribute("class");
    await page.click("#sidebar-toggle");
    await expect(page.locator("body")).toHaveClass(/sidebar-collapsed/);
    await page.click("#sidebar-toggle");
    expect(bodyClass).not.toContain("sidebar-collapsed");

    // API tanpa key harus 401
    const unauthorized = await request.get(`${baseURL}/api/v1/persons`);
    expect(unauthorized.status()).toBe(401);

    // Buat API key lewat UI
    await page.goto("/api-keys");
    await page.fill('input[name="name"]', "e2e");
    await page.click('button:has-text("Create key")');
    const apiKey = (await page.locator(".key-copy").getAttribute("data-copy"))!.trim();
    expect(apiKey.length).toBeGreaterThan(20);

    // endpoint model/training lama sudah tidak ada
    for (const p of ["/api/v1/models", "/api/v1/train"]) {
      const res = await request.post(`${baseURL}${p}`, { headers: { "X-API-Key": apiKey } });
      expect([404, 405]).toContain(res.status());
    }
    // key baru bisa diklik untuk copy, dan tabel hanya menampilkan prefix + suffix
    await expect(page.locator(".key-copy code")).toHaveText(apiKey);
    await expect(page.locator(".dt-table thead")).toContainText("Suffix");
    await expect(page.locator(".dt-table tbody")).not.toContainText(apiKey);
    await expect(page.locator('.dt-tools a[title="Buat API key"]')).toHaveCount(0);
    // switch DAN delete permanen harus ada berdampingan
    await expect(page.locator(".dt-action .switch").first()).toHaveCount(1);
    await expect(page.locator(".dt-action .dt-icon.danger").first()).toHaveCount(1);

    // switch aktif/non-aktif lewat PATCH
    const sw = page.locator(".switch").first();
    await expect(sw).toHaveAttribute("aria-checked", "true");
    await sw.click();
    await expect(page.locator(".switch").first()).toHaveAttribute("aria-checked", "false");
    await expect(page.locator(".dt-table tbody tr").first().locator("td").last()).toHaveText("disabled");
    // nyalakan lagi supaya langkah berikutnya tetap bisa memakai key
    await page.locator(".switch").first().click();
    await expect(page.locator(".switch").first()).toHaveAttribute("aria-checked", "true");

    // enroll 2 person, 10 gambar masing-masing
    const people: [string, string][] = [["raffi-ahmad", "raffi-ahmad"], ["maudy-ayunda", "maudy-ayunda"]];
    const ids: Record<string, string> = {};
    for (const [name, prefix] of people) {
      const files = images(prefix);
      expect(files.length).toBe(10);
      const create = await request.post(`${baseURL}/api/v1/persons`, {
        headers: { "X-API-Key": apiKey },
        multipart: { name, image: { name: path.basename(files[0]), mimeType: "image/jpeg", buffer: fs.readFileSync(files[0]) } }
      });
      expect(create.status()).toBe(201);
      ids[name] = (await create.json()).id;
      for (const file of files.slice(1)) {
        const add = await request.post(`${baseURL}/api/v1/person/${ids[name]}/images`, {
          headers: { "X-API-Key": apiKey },
          multipart: { image: { name: path.basename(file), mimeType: "image/jpeg", buffer: fs.readFileSync(file) } }
        });
        expect(add.status()).toBe(200);
      }
    }

    await page.goto("/dataset");
    await expect(page.locator("table thead th").first()).toHaveText("Action");
    await expect(page.locator("table")).toContainText("raffi-ahmad");
    await expect(page.locator("table")).toContainText("maudy-ayunda");
    await expect(page.locator("table")).not.toContainText("Validations");
    // nama bukan link lagi; navigasi lewat tombol ikon Vectors (aria-label)
    await expect(page.locator('table a.person-link')).toHaveCount(0);
    await page.click('tr:has-text("raffi-ahmad") a[aria-label="View vectors"]');
    await expect(page).toHaveURL(/dataset\/.+/);
    await expect(page.locator("h2").filter({ hasText: "raffi-ahmad" })).toBeVisible();
    await expect(page.locator("body")).toContainText("Embedding");

    // footer bahasa Indonesia + tombol ikon toolbar
    await page.goto("/dataset");
    await expect(page.locator(".dt-left")).toContainText("Show");
    await expect(page.locator(".dt-left")).toContainText("of total 2 rows");
    await expect(page.locator(".dt-tools a")).toHaveAttribute("href", "/dataset/new");
    await expect(page.locator(".dt-tools button[data-dt-refresh]")).toHaveCount(1);

    // rename person lewat aksi Edit (ikon)
    await page.click('tr:has-text("raffi-ahmad") a[aria-label="Edit name"]');
    await expect(page.locator('input[name="name"]')).toHaveValue("raffi-ahmad");
    await page.fill('input[name="name"]', "raffi-baru");
    await page.click('button:has-text("Save")');
    await page.goto("/dataset");
    await expect(page.locator("table")).toContainText("raffi-baru");

    // fokus search pulih setelah debounce selesai
    const search = page.locator('input[name="q"]');
    await search.click();
    await search.fill("raffi");
    await expect(page.locator("table")).toContainText("raffi-baru");
    await expect(page.locator("table")).not.toContainText("maudy-ayunda");
    await expect(page.locator('input[name="q"]')).toBeFocused();
    await page.fill('input[name="q"]', "");
    await expect(page.locator("table")).toContainText("maudy-ayunda");

    // training berbasis review: halaman baru tanpa "Train new head"/model versions
    await page.goto("/training");
    await expect(page.locator("h1")).toHaveText("Training");
    await expect(page.getByText("Train new head")).toHaveCount(0);
    await expect(page.locator("table")).toHaveCount(0);

    // hapus vektor: dialog konfirmasi reusable (bukan window.confirm) wajib muncul.
    // Ditaruh setelah training agar jumlah vektor masih memenuhi syarat minimum.
    await page.goto("/dataset");
    await page.click('tr:has-text("raffi-baru") a[aria-label="View vectors"]');
    await expect(page.locator("h2").filter({ hasText: "raffi-baru" })).toBeVisible();
    await expect(page.locator("section.card").first().locator("button[aria-label='Delete vector']")).toHaveCount(0);
    const vectorRows = page.locator(".dt-table tbody tr");
    const beforeVectors = await vectorRows.count();
    await vectorRows.first().locator("button[aria-label='Delete vector']").click();
    const dialog = page.locator("dialog#dlg-confirm");
    await expect(dialog).toBeVisible();
    await expect(dialog.locator("[data-dlg-title]")).toHaveText("Delete vector?");
    await dialog.locator("[data-dlg-cancel]").click();
    await expect(dialog).not.toBeVisible();
    await expect(vectorRows).toHaveCount(beforeVectors);
    await vectorRows.first().locator("button[aria-label='Delete vector']").click();
    await dialog.locator("[data-dlg-ok]").click();
    await expect(page).toHaveURL(/\/dataset\/.+/);
    await expect(vectorRows).toHaveCount(beforeVectors - 1);

    // route tambah vektor: /dataset/{id}/new-vector (bukan /vectors/new)
    await page.click(".dt-tools a");
    await expect(page).toHaveURL(/\/new-vector$/);
    await expect(page.locator("h1")).toHaveText("Add vector");
    await page.goto("/dataset");

    // playground: hasil 2 sisi + kotak wajah, tanpa datatable
    await page.goto("/playground");
    await page.setInputFiles('input[type="file"]', path.join(root, "uji", "raffi-ahmad-3.jpg"));
    await page.click('button:has-text("Test photo")');
    await expect(page.locator(".review-photo img")).toBeVisible();
    await expect(page.locator(".face-box").first()).toBeVisible();
    await expect(page.locator(".dt-table")).toHaveCount(0);
    await expect(page.locator(".review-side")).toContainText("MATCH");

    // kandidat review: tab Assign/New hanya menampilkan satu field, Decline tersedia
    await page.goto("/training");
    const assignTab = page.locator('[data-review-tab="assign"]');
    if (await assignTab.count()) {
      await expect(assignTab).toHaveAttribute("aria-selected", "true");
      await expect(page.locator('[data-review-panel="assign"]')).toBeVisible();
      await expect(page.locator('[data-review-panel="new"]')).toBeHidden();
      await expect(page.locator("#review-assign select")).toBeVisible();
      await expect(page.locator("#review-assign button:has-text(\'Decline\')")).toBeVisible();
      await expect(page.locator("#review-assign button:has-text(\'Save\')")).toBeVisible();

      // pindah ke tab New: hanya input nama yang tampil
      await page.click('[data-review-tab="new"]');
      await expect(page.locator('[data-review-panel="new"]')).toBeVisible();
      await expect(page.locator('[data-review-panel="assign"]')).toBeHidden();
      await expect(page.locator("#review-new input[name=\'name\']")).toBeVisible();

      // kembali ke Assign
      await page.click('[data-review-tab="assign"]');
      await expect(page.locator("#review-assign select")).toBeVisible();
    }

    const decideVisible = await page.locator('button:has-text("Yes, add vector")').count();
    if (decideVisible > 0) {
      const before = await request.get(`${baseURL}/api/v1/persons`, { headers: { "X-API-Key": apiKey } });
      const beforeBody = await before.json();
      const target = (beforeBody.data as Array<{ id: string; name: string; vectors: number }>)
        .find((p) => p.name === "raffi-baru")!;
      await page.click('button:has-text("Yes, add vector")');
      await expect(page).toHaveURL(/training/);
      const after = await request.get(`${baseURL}/api/v1/persons`, { headers: { "X-API-Key": apiKey } });
      const afterBody = await after.json();
      const updated = (afterBody.data as Array<{ id: string; vectors: number }>).find((p) => p.id === target.id)!;
      expect(updated.vectors).toBe(target.vectors + 1);
    }

    // playground tab Stream: tanpa kamera -> tombol start disabled + pesan jelas
    await page.goto("/playground");
    await page.click('button[role="tab"]:has-text("Stream")');
    await expect(page.locator("#panel-stream")).toBeVisible();
    await expect(page.locator("#panel-identify")).toBeHidden();
    const startBtn = page.locator("[data-stream-start]");
    await expect(startBtn).toBeVisible();
    // Tanpa izin kamera (context Playwright tanpa fake device) tombol disabled
    // atau pesan "camera unavailable" muncul setelah diklik.
    if (await startBtn.isEnabled()) {
      await startBtn.click();
      await expect(page.locator("[data-stream-status]")).toContainText("Camera unavailable", { timeout: 5000 });
    } else {
      await expect(page.locator("[data-stream-status]")).toContainText("Camera unavailable");
    }

    // Tombol Start/Stop tidak tampil bersamaan: Stop tersembunyi saat idle.
    expect(await page.locator("[data-stream-stop]").isHidden()).toBe(true);
    expect(await page.locator("[data-stream-start]").isVisible()).toBe(true);

    // endpoint signaling menolak tanpa sesi/key
    const noAuth = await request.get(`${baseURL}/ws/stream`);
    expect(noAuth.status()).toBe(401);

    // endpoint distances butuh sesi dashboard (bukan API key).
    // maxRedirects 0 agar 302/303 ke /login tidak diikuti (yang akan jadi 200).
    const keyOnly = await request.get(`${baseURL}/api/v1/person/${"00000000-0000-0000-0000-000000000000"}/distances`, {
      headers: { "X-API-Key": apiKey },
      maxRedirects: 0,
    });
    expect([302, 303, 401, 403]).toContain(keyOnly.status());

    // menu Evaluate terender
    await page.goto("/evaluate");
    await expect(page.locator("h1")).toHaveText("Evaluate");
    await expect(page.locator("[data-evaluate-add-btn]")).toBeVisible();
    await page.waitForFunction(() => document.querySelectorAll("[data-evaluate-select] option").length > 0);
    await page.click("[data-evaluate-add-btn]");
    await expect(page.locator(".evaluate-card")).toHaveCount(1);
    await page.click(".evaluate-card [data-remove]");
    await expect(page.locator(".evaluate-card")).toHaveCount(0);

    // REGRESI: panah select datatable hanya satu (dulu berulang karena aturan
    // dark memakai shorthand `background` yang mereset background-repeat/size).
    for (const theme of ["light", "dark"]) {
      await page.goto("/dataset");
      await page.evaluate((t) => {
        document.documentElement.classList.toggle("dark", t === "dark");
        localStorage.setItem("theme", t);
      }, theme);
      const sizing = await page.evaluate(() => {
        const el = document.querySelector("select.dt-size") as HTMLSelectElement | null;
        if (!el) return null;
        const cs = getComputedStyle(el);
        return {
          repeat: cs.backgroundRepeat,
          size: cs.backgroundSize,
          width: Math.round(el.getBoundingClientRect().width),
        };
      });
      expect(sizing, `dt-size ${theme}`).not.toBeNull();
      expect(sizing!.repeat).toBe("no-repeat");
      expect(sizing!.size).toContain("12px");
      expect(sizing!.width).toBeLessThan(120);
    }

    // REGRESI: field stream di Setting harus sewarna dengan field lain (dark).
    await page.goto("/setting");
    await page.evaluate(() => {
      document.documentElement.classList.add("dark");
      localStorage.setItem("theme", "dark");
    });
    const colors = await page.evaluate(() => {
      const read = (sel: string) => {
        const el = document.querySelector(sel) as HTMLElement | null;
        return el ? getComputedStyle(el).backgroundColor : null;
      };
      return {
        threshold: read('input[name="threshold"]'),
        fps: read('input[name="stream_fps"]'),
        maxFaces: read('input[name="stream_max_faces"]'),
        resolution: read('select[name="stream_resolution"]'),
      };
    });
    expect(colors.fps).toBe(colors.threshold);
    expect(colors.maxFaces).toBe(colors.threshold);
    expect(colors.resolution).toBe(colors.threshold);
    await page.evaluate(() => document.documentElement.classList.remove("dark"));

    // setting: threshold
    await page.goto("/setting");
    await page.fill('input[name="threshold"]', "0.5");
    await page.click('button:has-text("Save")');
    const toast = page.locator("#toast-stack .toast-ok");
    await expect(toast).toBeVisible();
    await expect(toast).toContainText("Settings saved");
    // toast sukses hilang sendiri
    await expect(toast).toHaveCount(0, { timeout: 8000 });

    // error form juga jadi toast
    await page.goto("/setting");
    await page.fill('input[name="new"]', "123");
    await page.fill('input[name="confirm"]', "123");
    await page.click('section.card:has-text("Change password") button:has-text("Change")');
    await expect(page.locator("#toast-stack .toast-error")).toBeVisible();

    // setting: batas stream dijaga dua lapis.
    await page.goto("/setting");
    // (1) klien: atribut max menolak 21 sebelum submit (HTML5 constraint validation).
    const streamMax = page.locator('input[name="stream_max_faces"]');
    await expect(streamMax).toHaveAttribute("max", "20");
    await expect(page.locator('input[name="stream_fps"]')).toHaveAttribute("max", "30");
    // (2) server: bila validasi klien dilewati, request ditolak (?error=stream).
    await page.evaluate(() => {
      const input = document.querySelector('input[name="stream_max_faces"]') as HTMLInputElement;
      input.removeAttribute("max");
      input.value = "21";
    });
    await page.click('section.card:has-text("General") button:has-text("Save")');
    await expect(page.locator("#toast-stack .toast-error")).toContainText("stream");

    // origins
    await page.goto("/origins");
    await page.fill('input[name="origin"]', "https://example.com");
    await page.click('button:has-text("Add")');
    await expect(page.locator("table")).toContainText("https://example.com");

    // swagger
    const swaggerUI = await request.get(`${baseURL}/swagger/`);
    expect(swaggerUI.status()).toBe(200);
    const swagger = await request.get(`${baseURL}/swagger/doc.json`);
    expect(swagger.status()).toBe(200);
    expect(await swagger.text()).toContain("/persons");

    // logout + login ulang
    await page.goto("/dashboard");
    await page.click('button:has-text("Logout")');
    await expect(page).toHaveURL(/login/);
    await page.fill('input[name="password"]', password);
    await page.click('button.login-submit');
    await expect(page).toHaveURL(/dashboard/);
  } finally {
    if (logs.length) {
      fs.mkdirSync(path.join(root, "test-results"), { recursive: true });
      fs.writeFileSync(path.join(root, "test-results", "console.log"), logs.join("\n"));
    }
  }
});
