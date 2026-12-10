package api

import (
	"encoding/json"
	"fmt"
	"net/http"
)

func (s *Server) pageDashboard(w http.ResponseWriter, r *http.Request) {
	st, err := s.st.Stats()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	trend, err := s.st.IdentifyTrend(7)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	recent, err := s.st.RecentActivityLastHour(8)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	labels := make([]string, 0, len(st.PerPerson))
	values := make([]int, 0, len(st.PerPerson))
	for _, p := range st.PerPerson {
		labels = append(labels, p.Name)
		values = append(values, p.Vectors)
	}
	chartJSON, _ := json.Marshal(map[string]any{"labels": labels, "values": values})
	trendJSON, _ := json.Marshal(trend)

	last7 := 0
	for _, n := range trend {
		last7 += n
	}
	delta := ""
	if len(trend) >= 2 {
		prev := trend[len(trend)-2]
		cur := trend[len(trend)-1]
		if prev > 0 {
			delta = fmt.Sprintf("%+.1f%%", float64(cur-prev)/float64(prev)*100)
		} else if cur > 0 {
			delta = "+100%"
		}
	}

	type activityRow struct {
		Name  string
		Count int
		When  string
	}
	act := make([]activityRow, 0, len(recent))
	for _, a := range recent {
		act = append(act, activityRow{a.Name, a.Count, a.Last.Format("02 Jan 15:04")})
	}

	matchRate := 0
	if last7 > 0 {
		matchRate = st.Match7d * 100 / last7
	}

	data := s.base("Dashboard", "dashboard")
	pending, _ := s.st.CountReviews()
	data["Stats"] = map[string]any{
		"Persons": st.Persons, "Vectors": st.Vectors, "Identifies": st.Identifies,
		"Match7d": st.Match7d, "Unknown7d": st.Unknown7d, "Last7": last7, "Delta": delta,
		"MatchRate": matchRate, "Pending": pending,
	}
	data["ChartJSON"] = string(chartJSON)
	data["TrendJSON"] = string(trendJSON)
	data["Activity"] = act
	s.render(w, r, "dashboard.html", data)
}
