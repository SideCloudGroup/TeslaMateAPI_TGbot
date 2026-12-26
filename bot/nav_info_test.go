package bot

import (
	"net/http"
	"strings"
	"testing"

	"teslamate-bot/models"
)

func TestBuildStatusNavLinesHiddenWithoutRoute(t *testing.T) {
	units := models.Units{UnitOfLength: "km"}
	if got := buildStatusNavLines(models.CarStatus{}, units); got != "" {
		t.Fatalf("no active route should render nothing, got %q", got)
	}
	blankDest := models.CarStatus{DrivingDetails: models.DrivingDetails{
		ActiveRoute: models.ActiveRoute{Destination: "   "},
	}}
	if got := buildStatusNavLines(blankDest, units); got != "" {
		t.Fatalf("blank destination should render nothing, got %q", got)
	}
}

func TestBuildStatusNavLinesContent(t *testing.T) {
	units := models.Units{UnitOfLength: "km"}
	route := models.CarStatus{DrivingDetails: models.DrivingDetails{ActiveRoute: models.ActiveRoute{
		Destination:       "住宅",
		EnergyAtArrival:   models.FlexInt(69),
		DistanceToArrival: models.Float2(7.86309),
		MinutesToArrival:  18.1,
	}}}
	got := buildStatusNavLines(route, units)
	for _, want := range []string{"导航前往: 住宅", "7.9", "18分钟", "69%"} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in %q", want, got)
		}
	}

	long := route
	long.DrivingDetails.ActiveRoute.MinutesToArrival = 95
	if got := buildStatusNavLines(long, units); !strings.Contains(got, "1时35分") {
		t.Errorf("95min should render 1时35分, got %q", got)
	}

	traffic := route
	traffic.DrivingDetails.ActiveRoute.TrafficMinutesDelay = 4
	if got := buildStatusNavLines(traffic, units); !strings.Contains(got, "+4分") {
		t.Errorf("traffic delay should show +4分, got %q", got)
	}
}

const navStatusJSON = `{"data":{"car":{"car_id":7,"car_name":"测试车"},"status":{"display_name":"测试车","state":"online","car_status":{"locked":true},"car_details":{"model":"3"},"driving_details":{"active_route":{"destination":"住宅","energy_at_arrival":69,"distance_to_arrival":7.86,"minutes_to_arrival":18.1}},"battery_details":{"battery_level":71,"rated_battery_range":356.7}},"units":{"unit_of_length":"km","unit_of_temperature":"C","unit_of_pressure":"bar"}}}`
const noNavStatusJSON = `{"data":{"car":{"car_id":7,"car_name":"测试车"},"status":{"display_name":"测试车","state":"online","car_status":{"locked":true},"car_details":{"model":"3"},"battery_details":{"battery_level":71,"rated_battery_range":356.7}},"units":{"unit_of_length":"km","unit_of_temperature":"C","unit_of_pressure":"bar"}}}`

func statusStub(t *testing.T, statusJSON string) *Handler {
	t.Helper()
	return newMenuTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/cars/7/status":
			_, _ = w.Write([]byte(statusJSON))
		case "/api/v1/cars/7/drives":
			_, _ = w.Write([]byte(`{"data":{"drives":[],"units":{"unit_of_length":"km"}}}`))
		default:
			http.NotFound(w, r)
		}
	})
}

func TestHandleStatusShowsNavigationOnlyWithRoute(t *testing.T) {
	got, err := statusStub(t, navStatusJSON).HandleStatus(7)
	if err != nil {
		t.Fatalf("HandleStatus() error = %v", err)
	}
	if !strings.Contains(got, "导航前往: 住宅") {
		t.Fatalf("should show navigation line, got:\n%s", got)
	}
}

func TestHandleStatusHidesNavigationWithoutRoute(t *testing.T) {
	got, err := statusStub(t, noNavStatusJSON).HandleStatus(7)
	if err != nil {
		t.Fatalf("HandleStatus() error = %v", err)
	}
	if strings.Contains(got, "导航前往") || strings.Contains(got, "预计到达电量") {
		t.Fatalf("navigation lines must be absent without route, got:\n%s", got)
	}
}
