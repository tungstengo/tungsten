# Media library

`field.Media` attaches files to any record without a column for them. The panel keeps them in its own `admin_media` table, in a collection named after the field, with each file's name, size and order, a picture's alt text and, for a JPEG, PNG or GIF, its size in pixels and one or two smaller copies.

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
| `.Image()` | Pictures only: JPEG, PNG, GIF, WebP, AVIF and BMP |
| `.Multiple(n)` | Up to `n` files; one without it |
| `.MaxKB(n)` | The largest upload, in kilobytes; 10 MB by default |
| `.Disk("s3")` | The storage disk, `public` by default: whoever has a file's address can open it, signed in or not |
| `.Private()` | Files open only for users who may see the record; see [Private files](#private-files) |
| `.Required()` | At least one file |

Users drop or pick files, move them left and right to set the order, and give each picture its alt text. On save, each picture gets a `thumb` (320 px) and, if it is larger than that, a `preview` (1280 px), made with Go's own image packages; JPEG, PNG and GIF are read, other pictures are kept as they are. Copies keep transparency as PNG.

## Private files

Files on the `public` disk have addresses that work for everyone who has one. For a scan, a contract or a photo of someone's ID, add `.Private()` to the `File` or `Media` field:

```go
field.File("contract").Private(),
field.Media("scans").Image().Multiple(8).Private(),
```

Its files go on the app's `local` disk, which has no public addresses, and the panel shows each at an address of its own. That address asks for the sign-in and the resource's rules every time: it opens for a user who sees the record (its `Query` and `Can`, their role) and the file on it. A file that only the form shows is for who may edit the record. The address in someone else's hands opens nothing, and neither does one a user kept after their rights were taken away.

Pictures, sound and video are shown; other files, a PDF among them, are downloaded. An `Image` or `Media` column of the same name follows the field.

- **More than one server.** The `local` disk belongs to one server. Name a private bucket instead: `.Private().Disk("s3")`. The panel cannot tell whether a bucket is closed: check that its files do not open by their own address.
- **In your own pages** you decide who may have the file. `MediaOf` gives no URL for one on a private disk, but says where it is: `web.DiskFile(storage.Use(it.Disk), it.Path)`.
- **A field that has files already.** `.Private()` says where new files go and does not move old ones. Move the files of a `File` field from `storage/app/public/admin/<resource>` to `storage/app/private/admin/<resource>`; for a `Media` field also set `disk` to `local` on its rows in `admin_media`.

The app refuses to start with `.Private()` on the `public` disk, and `admin:doctor` reports another local disk whose files anyone may open.

## In your code

```go
items, err := admin.MediaOf(ctx, "products", product.ID, "photos")
for _, it := range items {
    fmt.Println(it.URL, it.Thumb, it.Preview, it.Alt)
}
```

`Thumb` is up to 320 px wide or high and `Preview` up to 1280 px. Where there is no copy, the address of the original stands there: a picture within 1280 px has no `Preview` of its own, and a WebP, an AVIF, a BMP or a picture too large to be read has neither copy, so a page that shows its `Thumb` sends the whole file. A file that is no picture leaves both empty, and so does one that browsers do not draw, such as a HEIC or a TIFF: the panel lists it as a file.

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
- **Typed from bytes.** Every upload's type is read from its bytes, not its name or the browser's claim, and only these are taken: pictures, PDF, plain text, CSV and JSON, RTF, Word, Excel, PowerPoint and OpenDocument files, ZIP, 7z and gzip archives, and the usual audio and video. HTML, SVG, XML, files that start as a script (`#!/bin/sh`, `<?php`) and everything else are refused; other source code is stored as `.txt`.
- **Bounded work.** Thumbnails are made before the save's transaction, never while it holds the database. All pictures being decoded at once share a fixed 192 MB, about 130 megapixels of ordinary JPEG photos or 50 of PNG, so several large ones wait their turn. One too large for it (25 megapixels for a 16-bit PNG or a progressive JPEG), or a file over 40 MB, is kept without thumbnails.
- **Cleanup after commit.** Files left out of a save are removed once it commits; a record deleted for good takes its files along. A record in the trash keeps them.

CSV import leaves Media fields out, so a resource whose Media or File field is `Required()` cannot be imported: every row lacks the file.
