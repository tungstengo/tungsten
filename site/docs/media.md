# Media library

`field.Media` attaches files to any record without a column for them. The panel keeps them in its own `admin_media` table, in a collection named after the field, with each file's name, size, order and, for pictures, alt text, size in pixels and two smaller copies.

```go
func (Products) Form() []field.Field {
    return []field.Field{
        field.Text("name").Required(),
        field.Media("photos").Image().Multiple(8).Disk("public"),
    }
}

func (Products) Table() []column.Column {
    return []column.Column{column.Media("photos"), column.Text("name")}
}
```

Run `go run . migrate` after adding the first Media field. The list shows the first picture and how many there are; the record page shows them all.

## Options

| Option | What it does |
| --- | --- |
| `.Image()` | Pictures only, with thumbnails |
| `.Multiple(n)` | Up to `n` files; one without it |
| `.MaxKB(n)` | The largest upload, in kilobytes; 10 MB by default |
| `.Disk("public")` | The storage disk; the app's default disk otherwise |
| `.Required()` | At least one file |

Users drop or pick files, move them left and right to set the order, and give each picture its alt text. On save, each picture gets a `thumb` (320 px) and a `preview` (1280 px), made with Go's own image packages; JPEG, PNG and GIF are read, other pictures are kept as they are. Copies keep transparency as PNG.

## In your code

```go
items, err := admin.MediaOf(ctx, "products", product.ID, "photos")
for _, it := range items {
    fmt.Println(it.URL, it.Thumb, it.Preview, it.Alt)
}
```

For a page of records, such as the cover photos of a product list, `MediaOfMany` reads them all in one query, keyed by each record's id as text:

```go
photos, err := admin.MediaOfMany(ctx, "products", ids, "photos")
cover := photos[strconv.FormatInt(p.ID, 10)] // empty when the product has none
```

To attach a file that is already on a disk, from a seeder or an import:

```go
admin.AddMedia(ctx, admin.NewMedia{
    Resource: "products", RecordID: product.ID, Collection: "photos",
    Disk: "public", Path: "seed/mug.jpg", Alt: "A blue mug",
})
```

## What keeps it safe

- **Only your own uploads.** A save may attach only files the same user uploaded for that field. The stored name carries a signature keyed with the app key over the user, resource and field, so nothing is kept in the session and uploads running side by side never clash.
- **Each upload once.** An upload attached to one record cannot be attached to another, so deleting one never removes a file another record shows.
- **Typed from bytes.** An upload's type is read from its content: HTML, SVG and scripts are refused whatever their name says.
- **Bounded work.** Thumbnails are made before the save's transaction, never while it holds the database. Pictures decode within a fixed memory budget, about 40 megapixels for a photo, and two at a time; a larger one is kept without thumbnails.
- **Cleanup after commit.** Files left out of a save are removed once it commits; a record deleted for good takes its files along. A record in the trash keeps them.

CSV import leaves Media fields out.
