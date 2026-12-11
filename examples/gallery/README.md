# Harbour Motors: a public site and its back office in one binary

A used-car dealership built with the [admin panel](../../admin) and Go. Staff manage the lot at `/admin`; visitors browse the cars at `/` and ask about one. Both read the same tables, so a car put on sale in the panel is on the site at once, and a visitor's question is under the staff's bell a moment later.

| Where | What it shows |
| --- | --- |
| `/` | The week's picks and every car on the site, filtered by make, body, fuel and price, sorted by date, price or mileage. Cars for sale first, then reserved, then sold. |
| `/cars/{address}` | A car's photos, price and details, and a form to ask about it (checked, limited to three a minute per visitor). |
| `/admin` | Cars with tabs (for sale, reserved, sold, not on the site), filters, prices edited in the table, photos in the media library, "Mark as sold" and "Show on the site" in bulk. Makes. Questions, with "Mark as answered". A dashboard: cars for sale, stock value, sold in 30 days, questions waiting, questions per day, cars by make. |

How the two sides meet:

- **The site reads what the panel writes.** `Published` decides whether a car is on the site; `Featured` puts it among the week's picks. Photos come from the panel's media library through `admin.MediaOfMany`, one query for a page of cars.
- **The panel hears from the site.** A question sent from a car's page is saved and put under every member of staff's bell with `admin.Notify`, linked to the question in the panel.
- **The rules live in one place.** Questions come only from the site: the panel's `Can` refuses to create one. A sold car takes no more questions. "Mark as sold" records the date, which the dashboard counts by.

The site is plain server-rendered HTML: Go's `html/template` views embedded in the binary, a few lines of CSS, no JavaScript and no build step.

## Run it

```powershell
scripts/gallery-demo.ps1        # from the repository root; -Fresh reseeds
```

or by hand:

```sh
cd examples/gallery
cp .env.example .env
mkdir storage
go run . key:generate
go run . migrate:fresh --seed
go run .                        # http://127.0.0.1:8020 and http://127.0.0.1:8020/admin
```

Sign in to the panel as `dealer@example.com` with the password `password`, a local test account made by the seeder. The seed draws a photo for each car, so it takes a few seconds; `SEED_PHOTOS=few` gives photos to four cars only.

## Files

| File | What it holds |
| --- | --- |
| `main.go` | The app: the panel's settings, the site's routes and views |
| `site/` | The public site's handlers and views |
| `panel/` | The panel's resources and dashboard |
| `database/` | Migrations, the seeder and the drawn stand-in photos |
| `gallery_test.go` | The site and the panel, tested together |

## Hosted demo

`Dockerfile`, `demo.sh` and `railway.json` run the public demo at [demo.tungstengo.com](https://demo.tungstengo.com). Each start makes a new key and a freshly seeded SQLite database, serves for an hour (`DEMO_RESET_SECONDS`) and exits; the platform starts it again, so visitors' changes are gone within the hour. Build from the repository root: `docker build -f examples/gallery/Dockerfile .`. Set `APP_URL` to the demo's address; `TRUST_PROXY=true` trusts the platform's load balancer.
