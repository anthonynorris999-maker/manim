LawBot Canada
=============

Canadian federal law on your own computer: the Constitution and Charter,
every Act and regulation in force,
Acts as Parliament passed them, and rundowns for cars, insurance and business.

To start
  1. Copy the whole "LawBot Canada" folder out of the zip, for example to
     Documents. Do not run it from inside the zip.
  2. Double-click "LawBot Canada.exe". It opens in a window of its own.

  Windows may say "Windows protected your PC", because the app is not signed.
  Choose "More info", then "Run anyway".

  In the app, Settings can put a shortcut on your desktop.

Files
  LawBot Canada.exe   the app
  lawbot.db           the law; the app works without internet
  bills.json          the bills, if included; used when you update
  mydata.db           your notes, stars, folders and edits (made at first start)
  backups             daily copies of mydata.db

  mydata.db is the file to keep. Settings can also save a backup for you.

New version of the app
  Unpack it over the old folder. mydata.db is not in the zip, so your notes stay.

To carry it on a USB stick
  Put an empty file named portable.txt beside the app. It then leaves nothing on
  the computers you use it on, apart from what the browser itself keeps.

To change how it looks
  Open a terminal in the folder and run
      "LawBot Canada.exe" export
  That writes the pages to a "web" folder. Edit them, close LawBot and open it
  again. Delete the folder to go back.

If it does not start
  lawbot.log in the folder says why. If the folder cannot be written to, look in
  %LOCALAPPDATA%\LawBot Canada.

LawBot Canada gives legal information, not legal advice. It is not connected
with the Government of Canada. The official text always wins:
https://laws-lois.justice.gc.ca and https://www.parl.ca/legisinfo
