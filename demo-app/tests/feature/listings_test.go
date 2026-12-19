package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/commands"
	"app/jobs"
	"app/models"
	"app/services"
	"app/tests"
)

// The demo's scheduler gives the queue work every minute: one listing
// checked, two companies pinned on the map.
func TestRefreshingListingsQueuesWork(t *testing.T) {
	client := tests.New(t).Seed()
	queued := queuetest.New(client)

	if err := commands.RefreshListings(client.Context()); err != nil {
		t.Fatal(err)
	}
	queued.AssertPushedTimes[jobs.CheckListing](1)
	queued.AssertPushedTimes[jobs.PinOnMap](2)
}

type downMaps struct{}

func (downMaps) Locate(context.Context, string, string) (float64, float64, error) {
	return 0, 0, services.ErrMapsTimeout
}

type upMaps struct{}

func (upMaps) Locate(context.Context, string, string) (float64, float64, error) {
	return 51.5, -0.12, nil
}

func TestPinningOnTheMapFailsWhenTheServiceDoes(t *testing.T) {
	client := tests.New(t).Seed()
	company, err := model.Query[models.Company]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	services.From(client.Context()).Maps = upMaps{}
	client.Attempt(jobs.PinOnMap{Company: company}).AssertSucceeded()

	services.From(client.Context()).Maps = downMaps{}
	client.Attempt(jobs.PinOnMap{Company: company}).AssertFailed()

	client.Attempt(jobs.CheckListing{Company: company}).AssertSucceeded()
}

// The seeded admin shares a dashboard, so Dashboards does not open empty,
// and each of its widgets computes.
func TestTheDemoHasASharedDashboard(t *testing.T) {
	client := tests.New(t).Seed()
	viewer, err := model.Query[models.User]().WhereEq("email", "viewer@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&viewer)
	list := as.GetJSON("/admin/api/dashboards").AssertOK().AssertJSONPath("data.0.name", "Directory overview")
	var got struct {
		Data []struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(list.Body), &got); err != nil || len(got.Data) == 0 {
		t.Fatal(err, list.Body)
	}
	data := as.GetJSON(fmt.Sprintf("/admin/api/dashboards/%d/data", got.Data[0].ID)).AssertOK().AssertJSONCount("data", 5).AssertJSONPath("data.4.data.0.label", "Dental clinic")
	if strings.Contains(data.Body, `"failed":true`) {
		t.Fatalf("a widget failed:\n%s", data.Body)
	}
}
