import { describe, expect, it, vi, afterEach } from "vitest";
import { addFilesToInput, cameraHintFor } from "./photo-input.js";

class FakeDataTransfer {
  constructor() {
    this.items = { add: (file) => this.files.push(file) };
    this.files = [];
  }
}

const fakeInput = (multiple, files = []) => ({ multiple, files });

const file = (name) => ({ name });

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("addFilesToInput", () => {
  it("menambahkan file baru saat multiple", () => {
    vi.stubGlobal("DataTransfer", FakeDataTransfer);
    const input = fakeInput(true, [file("a.jpg")]);
    const result = addFilesToInput(input, [file("b.jpg")]);
    expect(result.map((f) => f.name)).toEqual(["a.jpg", "b.jpg"]);
    expect(input.files.map((f) => f.name)).toEqual(["a.jpg", "b.jpg"]);
  });

  it("mengganti file lama saat bukan multiple", () => {
    vi.stubGlobal("DataTransfer", FakeDataTransfer);
    const input = fakeInput(false, [file("a.jpg")]);
    const result = addFilesToInput(input, [file("b.jpg")]);
    expect(result.map((f) => f.name)).toEqual(["b.jpg"]);
  });
});

describe("cameraHintFor", () => {
  it("memetakan keadaan kamera ke pesan Indonesia", () => {
    expect(cameraHintFor("insecure")).toContain("https");
    expect(cameraHintFor("denied")).toContain("Izin kamera ditolak");
    expect(cameraHintFor("nodevice")).toBe("Tidak ada kamera terdeteksi.");
    expect(cameraHintFor("ok")).toBe("");
  });

  it("aman untuk keadaan tak dikenal", () => {
    expect(cameraHintFor("entah")).toBe("");
  });
});
