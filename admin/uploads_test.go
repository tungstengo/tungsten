package admin_test

import (
	"fmt"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
)

// An upload no save used is deleted a day later; one a save used, or one
// a record holds although no save claimed it (written past the panel), is
// kept.
func TestUnsavedUploadsArePruned(t *testing.T) {
	client := newApp(t, allow).Freeze()
	upload := func() string {
		return jsonField(t, client.Upload("/admin/api/upload?resource=companies&field=logo", nil, webtest.FakeImage("file", "l.png", 8, 8)).AssertCreated(), "path")
	}
	saved, unsaved, elsewhere := upload(), upload(), upload()
	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Ada", "city": "Ankara", "logo": saved}).AssertCreated()
	if err := model.Create(client.Context(), &Company{Name: "Bora", City: "Bursa", Logo: &elsewhere}); err != nil {
		t.Fatal(err)
	}

	client.Travel(23 * time.Hour)
	client.Command("admin:prune-uploads").AssertSuccessful().AssertErrorOutputContains("Deleted 0 unused uploads.")
	client.Disk("public").AssertExists(unsaved)

	client.Travel(2 * time.Hour)
	client.Command("admin:prune-uploads").AssertSuccessful().AssertErrorOutputContains("Deleted 1 unused uploads.")
	disk := client.Disk("public")
	disk.AssertExists(saved)
	disk.AssertExists(elsewhere)
	disk.AssertMissing(unsaved)
	client.AssertDatabaseMissing("admin_uploads", db.Values{"path": unsaved})
	client.AssertDatabaseHas("admin_uploads", db.Values{"path": elsewhere})
	if n, err := db.Table("admin_uploads").WhereNull("claimed_at").Count(client.Context()); err != nil || n != 0 {
		t.Fatalf("%d uploads left unclaimed (%v), want 0: the kept one is claimed so it is not looked at again", n, err)
	}
}

// A user may upload Config.UploadQuotaMB (ADMIN_UPLOAD_QUOTA_MB) a day;
// the next file waits.
func TestUploadQuota(t *testing.T) {
	client := newApp(t, allow, laraveltest.Env(map[string]string{"ADMIN_UPLOAD_QUOTA_MB": "1"}))
	first := jsonField(t, client.Upload("/admin/api/upload?resource=companies&field=logo", nil, webtest.FakeImage("file", "l.png", 8, 8)).AssertCreated(), "path")
	// The day's uploads so far, made to weigh the whole megabyte.
	if _, err := db.Table("admin_uploads").WhereEq("path", first).Update(client.Context(), db.Values{"size": 1 << 20}); err != nil {
		t.Fatal(err)
	}
	client.Upload("/admin/api/upload?resource=companies&field=logo", nil, webtest.FakeImage("file", "l.png", 8, 8)).
		AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "upload_quota").AssertJSONPath("errors.file.0.value", 1)
}

// A Media field's files are claimed by the save that attaches them, and a
// save that fails claims nothing.
func TestMediaSavesClaimTheirUploads(t *testing.T) {
	client := newGiftApp(t)
	kept, dropped := uploadPhoto(t, client, 20, 10), uploadPhoto(t, client, 20, 10)
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "", "photos": []any{map[string]any{"path": dropped, "name": "a.png"}}}).AssertUnprocessable()
	client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Mug", "photos": []any{map[string]any{"path": kept, "name": "b.png"}}}).AssertCreated()
	for path, claimed := range map[string]bool{kept: true, dropped: false} {
		n, err := db.Table("admin_uploads").WhereEq("path", path).WhereNotNull("claimed_at").Count(client.Context())
		if err != nil || (n == 1) != claimed {
			t.Errorf("%s claimed = %v (%v), want %v", path, n == 1, err, claimed)
		}
	}
}

// The clean-up runs at seventeen past, off the top of the hour where an
// app's own hourly work runs.
func TestPruneRunsOffTheHour(t *testing.T) {
	client := newApp(t, allow)
	client.Command("schedule:list").AssertSuccessful().AssertOutputContains("admin-prune-uploads  17 * * * *")
}

// Uploads that cannot be deleted, such as those on a disk the app no longer
// has, do not keep the ones after them: a whole batch of them is passed
// over, the rest is deleted, and the run says what it left.
func TestAnUploadThatCannotBeDeletedStopsNoOther(t *testing.T) {
	client := newApp(t, allow).Freeze()
	var stuck []db.Values
	for i := range 501 {
		stuck = append(stuck, db.Values{"path": fmt.Sprintf("admin/companies/%d.png", i), "disk": "gone", "user_id": "1", "size": 1, "created_at": time.Now().UTC().Add(-48 * time.Hour)})
	}
	if err := db.Table("admin_uploads").Insert(client.Context(), stuck...); err != nil {
		t.Fatal(err)
	}
	unused := jsonField(t, client.Upload("/admin/api/upload?resource=companies&field=logo", nil, webtest.FakeImage("file", "l.png", 8, 8)).AssertCreated(), "path")
	client.Travel(25 * time.Hour)
	client.Command("admin:prune-uploads").AssertFailed().
		AssertErrorOutputContains("Deleted 1 unused uploads.").
		AssertErrorOutputContains("501 unused uploads could not be deleted").AssertErrorOutputContains("gone")
	client.Disk("public").AssertMissing(unused)
	client.AssertDatabaseCount("admin_uploads", 501)
}
