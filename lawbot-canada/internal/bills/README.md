# bills

Downloads every bill that Parliament's LEGISinfo publishes, House and Senate, from
the 35th Parliament (1994) to today, and turns it into `ingest.Bill`.

    list, err := bills.Refresh(ctx, client, saved, progress) // Fetch when nothing is saved
    err = bills.Save(path, list)

A `*bills.PartialError` comes together with usable bills. Any other error does not,
except when the context was cancelled: then the bills read so far come back.

## Source

Only `https://www.parl.ca` is contacted:

- `/legisinfo/en/bills/json` lists the current session
- `/legisinfo/en/bills/json?parlsession=44-1` lists one session, in one answer
- `/legisinfo/en/bill/44-1/c-18/json` is the full record of one bill

At most 3 requests run at once and they start at least 150 ms apart. The first run
makes about 7,200 of them. After that, only bills that can still change are asked for.
A session that does not exist gives an empty list, which is how new ones are found.

To try it on the real website, with every answer kept on disk:

    LAWBOT_LIVE=/some/folder go test -run 'TestLive$' -v -timeout 3h ./internal/bills/

## Terms

- [Important notices of www.parl.ca](https://www.parl.ca/ImportantNotices-e.html)
  (opened on 2026-12-25): the content is covered by the Copyright Act, and permission to
  reproduce it "may be sought from the appropriate source". For the proceedings of the
  House it points to the Speaker's permission, and for Senate committees to a separate one.
- [Speaker's permission](https://www.ourcommons.ca/en/important-notices) (read through a
  search engine only, not opened): the proceedings of the House may be reproduced if the
  copy is accurate and is not presented as official. It does not cover commercial use for
  financial gain. That needs written approval from the Office of the Speaker.

Neither page names LEGISinfo data. Ask before selling anything built on it.
The bill summaries by the Library of Parliament are not copied.

## Coverage

- 37th Parliament (2001) to today: full records.
- 35th and 36th Parliaments (1994 to 2000): LEGISinfo promises only
  [essential data](https://www.parl.ca/legisinfo/en/help), such as numbers and titles, and
  the text of most bills (opened on 2026-12-25). 506 of the 658 bills of the 35th name no
  sponsor.
- Before 1994: LEGISinfo has nothing, so this package has nothing. Scans of the printed
  bills from 1867 on are at
  [Canadian Parliamentary Historical Resources](https://parl.canadiana.ca), by the Library
  of Parliament and the Canadian Research Knowledge Network (seen through a search engine
  only, not opened). They are images, not data.
