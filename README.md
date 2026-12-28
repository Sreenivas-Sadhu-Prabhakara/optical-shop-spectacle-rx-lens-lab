# Optical Shop: Spectacle Rx & Lens-Lab Order Manager

A free, single-binary tool for optical shops. It records the spectacle prescription per eye, sends the lab an order with every parameter it needs, tracks each job through **ordered → at the lab → fitted → ready → collected**, prepares the "ready for collection" SMS or WhatsApp message for you to send, and keeps the Rx and warranty on file for the next visit and for remakes.

It is part of **Open MSME**, open-source software for micro and small businesses in India and the Philippines: <https://sreenivas-sadhu-prabhakara.github.io/openmsme/>.

It runs on your own machine. It serves a small web page from the binary and keeps everything in one local JSON file. It makes no outbound network connection.

## What it does

- **Prescription per eye.** SPH, CYL, axis and ADD in quarter-dioptre steps, horizontal and vertical prism with base, and PD as binocular or right/left, plus near PD. It refuses:
  - a non-zero power typed without a sign;
  - an axis with no cylinder, or a cylinder with no axis;
  - axis 0 (write 180);
  - ADD for one eye only;
  - right + left PD that does not equal the binocular PD;
  - a near PD wider than the distance PD.

  It warns, without refusing, when the eyes mix plus and minus cylinder or the ADDs differ. Before saving it reads the Rx back in words.
- **Lab order with all parameters.** Frame (description, colour, size, customer's own), lens design (single vision distance, single vision reading, bifocal, progressive), index, material, coatings, tint (type, colour, depth), and which lenses to make (both, right only, left only). An order the lab could not make as asked is refused: a progressive with no fitting height, a bifocal with no segment height, a design that needs an ADD on an Rx without one, reading glasses with no near PD, a tint without a colour. The order prints:
  - each eye labelled R (OD) / L (OS);
  - a plus/minus-cylinder cross-check;
  - for reading glasses, the **near power** (distance SPH + ADD) as the power to make.

  You can print it or copy it as text.
- **Job status.** An append-only log per job. A job only moves forward. "Ready" requires ticking that the finished lenses were checked against the order, and "collected" requires "ready". A step recorded by mistake is taken back by a new entry with a reason; the original stays, struck through. A cancellation needs a reason.
- **Ready message.** Prepared as an `sms:` link and a `wa.me` link that open on your own phone with the text filled in. The tool sends nothing. You mark the customer as told, and the page never shows a prepared message as sent. If "ready" is taken back after the customer was told, the job carries a red warning.
- **Rx and warranty on file.** A prescription is never edited. A correction is a new Rx that names the one it corrects, with a reason. Before saving, the tool lists the jobs already ordered on the old figures; afterwards they stay flagged, and new orders on the old Rx are refused. Every job keeps a copy of the Rx it was made on. Lens and frame warranty months are your own terms, counted from the collection date. A remake links to its original and shows the original's warranty on the day the remake was opened.
- **Look-alike customers.** A new customer with the same mobile number, the same name ignoring case, spaces and punctuation, or the same first initial and surname ("A. Rao" and "Asha Rao") is stopped. The existing record is shown beside it, and you can save anyway if it is a different person.

## Who it's for

Optical retail shops and small optometry practices in India and the Philippines that order lenses from an outside fitting lab.

## The named rules it implements

The tool applies **no statute, tax rate, form or legal deadline**. What it does implement:

| What | Basis | Source, checked 28 December 2026 |
| --- | --- | --- |
| Transposition between minus and plus cylinder (sphere + cylinder, cylinder sign changed, axis ± 90°) | Standard optics | General optics; tested in `internal/optical/rx_test.go` |
| Reading-only single vision surfaced at distance SPH + ADD | Standard optics | General optics; tested in `internal/optical/misc_test.go` |
| `sms:` link with a `body` field, percent-encoded | RFC 5724, URI scheme for GSM SMS | <https://www.rfc-editor.org/rfc/rfc5724> |
| WhatsApp click-to-chat: `https://wa.me/<number>?text=<url-encoded>`, number in full international form without + or punctuation | WhatsApp Help Center | <https://faq.whatsapp.com/5913398998672934/> |
| Lab order layout | **This tool's own working layout.** No lab or regulator prescribes it. Check it against your lab's order form. | `internal/optical/laborder.go` (the one file it lives in) |
| Sanity limits: SPH ±30.00, CYL ±10.00, ADD +0.25 to +4.00, binocular PD 40–85 mm, monocular PD 20–45 mm, fitting/segment height 8–40 mm | **This tool's own bounds** for catching a slipped decimal point, not clinical limits | `internal/optical/rx.go`, `order.go` |
| Warranty runs to the day before the same date N months after collection, or to the month's last day if that date does not exist | **This tool's own convention**; the months are your shop's terms | `internal/optical/date.go` |

Prescriptions are health information. Data-protection law in both countries applies to it: in the Philippines, the Data Privacy Act of 2012 (Republic Act No. 10173); in India, the Digital Personal Data Protection Act, 2023. **Not verified:** I tried to read the official RA 10173 text at privacy.gov.ph and senate.gov.ph on 28 December 2026 and both refused access (HTTP 403). This README therefore names no section and makes no claim about what either Act requires of you.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
go build -o optical-shop-spectacle-rx-lens-lab .
./optical-shop-spectacle-rx-lens-lab -addr 127.0.0.1:8080 -data ./optical-shop-spectacle-rx-lens-lab-data.json
```

Open <http://127.0.0.1:8080>. Set the shop name and country under **Shop & data** first. The country decides how a local mobile number is read: in India, `98765 43210` is stored as `+919876543210`; in the Philippines, `0917 123 4567` is stored as `+639171234567`. A number written with `+` and a country code is kept as written.

Tests: `gofmt -l .` (empty), `go vet ./...`, `go test ./...`.

## Where the data is, and who can read it

Everything is in the one file named by `-data`. The file is created on the first save and written atomically: a temporary file in the same folder, then renamed over the old one. Its mode is `0600`, so only the computer account that runs the tool can read it, plus anyone who can sign in as that account, any administrator, and anyone who copies the file. It holds customers' names, mobile numbers and prescriptions. Back it up by copying the file while the tool is stopped.

An empty, cut-off or unreadable data file is refused at start-up with its path named. It is never opened as an empty book.

The ready message names the job and the shop and nothing of the prescription. Job and customer IDs (`J-0001`, `C-0001`) are the only identifiers in the printed order, and none goes into a file name.

## Scope and accuracy

- It does **not** examine eyes or write prescriptions. It records what a licensed practitioner wrote, as typed.
- It does **not** check finished lenses. "Ready" records that **you** say you checked them.
- It does **not** send SMS or WhatsApp messages. It opens your phone's app with the text filled in, and you send it. "Told" is what you mark, not a delivery receipt.
- It has **no** lens catalogue, prices, billing, payments or a lab's own product codes. Index is chosen from 1.50, 1.53, 1.56, 1.59, 1.60, 1.67 and 1.74; any other lens goes in the notes.
- Prism is recorded as one horizontal and one vertical component per eye. Anything else on the slip (slab-off, base curve, decentration instructions) goes in the notes, which print on the order.
- A 10-digit number starting with 9 is a valid mobile shape in both India and the Philippines, so the shop's country decides which code it gets. The page shows the stored `+91` or `+63` number back so you can see it is right. An Indian landline with an STD code such as 080 can be mistaken for a mobile number.
- One shop, one computer. There is no sync between devices. Two browser windows open on the same book can show stale figures until reloaded.
- Look-alike matching catches case, spacing, punctuation, an initial for a first name, and a shared number. It does not catch misspellings ("Meera" and "Mira").

MIT licensed.
