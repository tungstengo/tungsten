# Selvane: four hotels, their site and their back office in one binary

Try it at [hotel.tungstengo.com](https://hotel.tungstengo.com), and its back office at [/admin](https://hotel.tungstengo.com/admin) with the accounts on the sign-in page; it resets every hour.

A small hotel group built with the [admin panel](../../admin) and Go. Guests look at the houses, see what is free on their dates and book at `/`; staff run the stays at `/admin`. Both sell rooms through one package, `booking`, which never sells a room twice for a night, whoever asks at the same moment. Selvane and its four houses are invented.

| Where | What it shows |
| --- | --- |
| `/` | The group as the story of one night, a house at a time, each with its cheapest night |
| `/houses/{house}` | A house: its rooms, dinner, how to get there, what guests wrote, and a form to ask a question |
| `/rooms`, `/houses/{house}/rooms` | Every room, or a house's, with what is free on the asked dates first |
| `/houses/{house}/rooms/{room}` | A room: photos, rates, extras, an offer code, the price as it is chosen, and booking |
| `/stay/{secret}` | The guest's own page: the stay, what it costs, cancelling while the rate allows, and a review once they have left |
| `/admin` | The front desk, housekeeping, prices, guests' words and the group, by role and by house (below) |

## The back office

Each house is a tenant of the panel: whoever works in one sees its rows and none of another's. The director works in every house and has the group's own page.

- **Front desk:** reservations with tabs (to come, in house, departed, cancelled, to give back), "New booking" that sells through the same package as the site, check in, take a payment, check out (which writes the invoice, numbered without a gap), add an extra, move to another room, give money back, cancel. Guests, payments, invoices.
- **Room chart:** every room, the weeks ahead, a bar for each stay. Drag a stay to another room; select empty days to book them. It is the `timeline` folder, written as a plugin.
- **Housekeeping:** the rooms to do today, urgent first when a guest arrives in them, "Start" and "Done". Repairs, which can close a room until fixed.
- **Prices:** seasons, rates, offer codes with their limits, extras.
- **Guests' words:** reviews, shown on the site only once the house has read them, with the house's answer under them; questions sent from a house's page, with "Book a room for them".
- **Dashboard:** who arrives and leaves today, rooms taken tonight and in the next weeks, rooms to do, repairs, and, for the manager, the last twelve months, the average night, how and how far ahead guests book.
- **The group:** the houses side by side, for the director.

Roles: the manager runs a house, the front desk books and takes money but gives none back, housekeeping sees rooms and repairs. The director changes what each role may do on the Roles page; a few rules hold whatever it says, in the resources' `Can`.

## Run it

```sh
cd examples/hotel
cp .env.example .env
go run . key:generate
go run . migrate:fresh --seed     # about ten seconds
go run .                          # http://127.0.0.1:8030 and /admin
```

Local test accounts made by the seeder, all with the password `password`:

| Email | Who |
| --- | --- |
| `director@example.com` | The director: every house, and the group's page |
| `manager@example.com` | The manager of the Pilot Station |
| `desk@example.com` | Front desk of the Pilot Station |
| `rooms@example.com` | Housekeeping of the Pilot Station |
| `floats@example.com` | A desk clerk who works in two houses |

The seed is a year of stays behind today and four months ahead, made up, with reviews, questions, payments and this morning's rooms to do. `HOTEL_SEED=large` makes ten years and twenty times the guests (about 150,000 stays and 320,000 sold nights) to see how the panel holds up; use PostgreSQL for it, by setting `DATABASE_URL=postgres://…`.

The morning's work runs at five past five by itself when the scheduler runs (`go run . schedule:run` each minute, or `go run . hotel:morning` by hand): guests who never came become no-shows and their nights go back on sale, and the rooms of guests who stay on get a tidy.

## Tests

```sh
go test ./...
```

They seed a month instead of a year (`HOTEL_SEED=small`). Among them: forty people book the last three rooms at once and exactly three get one; ten payments at once take the money once; invoices have no gap; nobody reaches another house's rows in any resource, by list, by id, by export or by action. With `HOTEL_TEST_DATABASE_URL` set to a PostgreSQL database they run there.

## Files

| File | What it holds |
| --- | --- |
| `main.go` | The app: the panel's settings, the site, the scheduler |
| `booking/` | Selling rooms: what is free, prices, offer codes, booking and cancelling |
| `desk/` | The working day: check in and out, money, cleaning, repairs, invoices, the morning |
| `reviews/` | Reviews: who may write one, showing, hiding and answering |
| `site/` | The public site's handlers, views and assets |
| `panel/` | The panel's resources, dashboard, the group's page and the room chart's data |
| `timeline/` | The room chart, as a plugin |
| `database/` | Migrations, the four houses and the seeder |
| `PHOTOS.md` | Where each photograph comes from, and its licence |

## Hosted demo

`Dockerfile` and `demo.sh` run the public demo at [hotel.tungstengo.com](https://hotel.tungstengo.com). Each start makes a new key and a freshly seeded SQLite database (about five seconds), serves for an hour (`DEMO_RESET_SECONDS`) and exits; the platform starts it again, so visitors' changes are gone within the hour. `DEMO=true` puts a note above every page, and each visitor may upload 25 MB a day. Build from the repository root: `docker build -f examples/hotel/Dockerfile .`. Set `APP_URL` to the demo's address; `TRUST_PROXY=true` trusts the platform's load balancer.
