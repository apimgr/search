package cmd

import "testing"

func TestStatusViewFormatsOnlyHumanResponseTime(t *testing.T) {
	data := map[string]interface{}{
		"response_time": int64(1250),
		"status":        "healthy",
		"uptime":        "2d 5h 30m",
	}
	view := statusView(data)
	statusData, ok := view.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("status JSON data type = %T, want map[string]interface{}", view.Data)
	}
	if statusData["response_time"] != int64(1250) {
		t.Fatalf("status JSON data changed response_time: %#v", statusData["response_time"])
	}
	if statusData["uptime"] != "2d 5h 30m" {
		t.Fatalf("status JSON data changed uptime: %#v", statusData["uptime"])
	}
	responseTimeFound := false
	uptimeFound := false
	for _, row := range view.Rows {
		if row[0] == "response_time" && row[1] != "1 second" {
			t.Fatalf("status response_time row = %q", row[1])
		} else if row[0] == "response_time" {
			responseTimeFound = true
		} else if row[0] == "uptime" && row[1] == "2 days 5 hours" {
			uptimeFound = true
		}
	}
	if !responseTimeFound || !uptimeFound {
		t.Fatalf("status rows missing human response time or uptime: %#v", view.Rows)
	}
}
