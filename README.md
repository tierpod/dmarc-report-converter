dmarc-report-converter
======================

Convert DMARC report files from xml to human-readable formats. Files can be located on a local
filesystem or on an IMAP server.

Example of html_static output:
![html](screenshots/html_static.png)

Support input formats:

* **.xml** file: dmarc report in xml format

* **.gz** file: gzipped dmarc report in xml format

* **.zip** file: zipped dmarc report in xml format

* **.eml** file: an electronic mail format or email saved in plain text - dovecot-report-converter
  tries to extract .xml, .gz or .zip attachments from found eml files to `input.dir`

Support output formats:

* **html_static** output file is a HTML, generated from builtin template htmlStaticTmpl (consts.go).
  This format uses bootstrap hosted on bootstrapcdn, so you don't need to configure self-hosted
  bootsrap assets.

* **html** output file is a HTML, generated from builtin template htmlTmpl (consts.go ).
  This format uses self-hosted bootsrap and javascript assets, so you need to configure your web
  server and *output -> assets_path* option.

* **txt** output file is the plain text, generated from builtin template txtTmpl (consts.go).

* **json** output file is the json, represents dmarc.Report struct.

* **external_template** output file generated from external template file. Path to this file
  must be set with *output -> external_template* option. Builtin template txtTmpl (consts.go) can
  be used as example.

Installation
------------

1. Get installation archive. There are two ways: download pre-built archive from
   [github releases](https://github.com/tierpod/dmarc-report-converter/releases) page or
   [build from sources](#building-from-sources)

2. Unpack to destination directory, for example to "/opt":

   ```bash
   sudo tar -xvf dmarc-report-converter*.tar.gz -C /opt
   ```

3. Copy example config file and [edit](#configuration):

   ```bash
   cd /opt/dmarc-report-converter/
   sudo cp config.dist.yaml config.yaml
   sudo nano config.yaml
   ```

4. If you want to use "html" output, you have to configure your web server to serve **assets**
   directory and change assets_path in configuration file. Example for nginx:

   ```bash
   sudo cp -r assets /usr/share/nginx/html
   ```

   config.yaml:

   ```yaml
   output:
     assets_path: "/dmarc/assets"
   ```

   location configuration:

   ```nginx
   location /dmarc/ {
       root /usr/share/nginx/html;
       autoindex           on;
       autoindex_localtime on;
   }
   ```

    and go to the http://your-web-server/dmarc

5. To convert reports every day, [configure systemd timer](#running-daily-with-systemd) or add a
   daily crontab job:

   ```bash
   sudo cp install/dmarc-report-converter.sh /etc/cron.daily/dmarc-report-converter
   ```

### Running daily with systemd

Installation archive contains systemd service and timer files inside **install** directory. The
service executes `/opt/dmarc-report-converter/dmarc-report-converter -config ./config.yaml`, the
timer starts it every day.

1. Copy files:

   ```bash
   cd /opt/dmarc-report-converter/
   sudo cp install/dmarc-report-converter.service install/dmarc-report-converter.timer /etc/systemd/system/
   ```

2. The service runs as user and group *nginx*. If you want to use another user (for example,
   *www-data* on debian/ubuntu) or installation directory, change **User**, **Group**,
   **WorkingDirectory** and **ExecStart**:

   ```bash
   sudo nano /etc/systemd/system/dmarc-report-converter.service
   ```

3. This user must be able to read config.yaml, and to write to **input -> dir** and to the directory
   from **output -> file**. Example for user *nginx*, replace directories with yours:

   ```bash
   sudo chown nginx:nginx config.yaml
   sudo chmod 0600 config.yaml
   sudo mkdir -p /opt/dmarc-report-converter/data /var/www/html/dmarc
   sudo chown -R nginx:nginx /opt/dmarc-report-converter/data /var/www/html/dmarc
   ```

4. Run the service once and check the log:

   ```bash
   sudo systemctl daemon-reload
   sudo systemctl start dmarc-report-converter.service
   sudo journalctl -u dmarc-report-converter.service
   ```

5. Enable the timer. Don't enable the service itself, otherwise it will be also executed on every
   boot:

   ```bash
   sudo systemctl enable --now dmarc-report-converter.timer
   systemctl list-timers dmarc-report-converter.timer
   ```

The timer starts the service at midnight, local time. If you use
[periods](#reports-for-several-periods), choose a time at least several hours after midnight UTC. To
change the time, execute:

```bash
sudo systemctl edit dmarc-report-converter.timer
```

and add (an empty value removes the default time):

```ini
[Timer]
OnCalendar=
OnCalendar=*-*-* 08:30:00 UTC
```

### docker compose

There is a Docker Compose wrapper created by @nielsbom (thanks!):

https://github.com/nielsbom/dmarc_report_viewer

### Nix

There is a Nix package [dmarc-report-converter][1] created by @Nebucatnetzer (thanks!):

Configuration
-------------

Copy config/config.dist.yaml to config.yaml and change parameters:

* **lookup_addr** (bool): perform reverse lookup? If enabled, may take some time.

* **lookup_limit** (int): limit lookup pool size; must be positive; default = 50

* **merge_reports** (bool): merge multiple similar reports to one?

* **merge_key** (string): Go template string used to generate a key to merge
  reports.  Only used when `merge_reports` is enabled.
  Default is `{{ .ReportMetadata.OrgName }}!{{ .ReportMetadata.Email }}!{{ .PolicyPublished.Domain }}`.

* **periods** *(optional section)*: list of periods to generate reports for, see
  [Reports for several periods](#reports-for-several-periods)

  * **name** (str): period name, can be used as `{{ .Period }}` in **output -> file** and
    **output -> clean_dir**

  * **days** (int): use only reports which ended within this number of days. If not set, use all
    reports

* **log_debug** (bool): print debug log messages?

* **log_datetime** (bool): add datetime to log messages?

**input** section:

* **dir** (str): directory with input files

* **delete** (bool): delete source files after conversion?

* **imap** *(optional section)*: dmarc-report-converter can fetch reports from IMAP server and save
  them to **input -> dir** before conversion started. To achieve this, configure this subsection.

  * **server**, **username**, **password**, **mailbox** (str): IMAP server address, credentials and
    mailbox name

  * **delete** (bool): delete email messages from IMAP server if reports are fetched successfully

  * **debug** (bool): print debug messages during IMAP session?

  * **security** (str): select encryption between "tls" (default), "starttls" or "plaintext"

**output** section:

* **file** (str): output file, should be string or golang template. If value is empty string *""* or
  *"stdout"*, print result to stdout. Inside golang template any field from *dmarc.Report* struct
  can be used, or shortcuts *.ID*, *.TodayID*, *.Period*. Useful fields:

  * `{{ .PolicyPublished.Domain }}`: your domain, which the report is about

  * `{{ .ReportMetadata.OrgName }}`: name of the organization which sent the report. Some
    organizations send reports for different services from the same email, so it's better to use both
    of them

  * `{{ .ReportMetadata.Email }}`: email of the organization

  * `{{ .ReportMetadata.ReportID }}`: report identifier

  * `{{ .ReportMetadata.DateRange.Begin.UTC.Format "2006-01-02" }}`: begin date of the report (UTC),
    the argument is the golang time format. Enclose the whole value in single quotes, because the
    format contains double quotes

  If **merge_reports** is enabled with the default **merge_key**, there is only one report for each
  combination of domain, organization name and email, so report identifier is not needed:

  ```yaml
  output:
    file: '/var/www/html/dmarc/{{ .PolicyPublished.Domain }}/{{ .ReportMetadata.OrgName }}!{{ .ReportMetadata.Email }}!{{ .ReportMetadata.DateRange.Begin.UTC.Format "2006-01-02" }}.html'
  ```

* **clean_dir** (str, *optional*): directory to delete outdated output files from, should be string or
  golang template with *.Period*. After conversion, all files from this directory and its
  subdirectories are deleted, if they have the same extension as **output -> file** and were not
  written by the current run

* **format** (str): output format (txt, json, html_static, html, external_template)

* **assets_path** (str, *optional for html format*): path to assets for html output format.

* **external_template** (str, *mandatory for external_template format*): path to external template
  file

Templates
---------

External templates can reference to dmarc.Report struct as `.` (dot, see consts.go for example).

Additional functions can be used:

* `now "2006-2-1"` returns current date and time, first argument is the golang time format.

Daily reports
--------------

If you want to convert reports daily:

* Set **input -> delete: yes** and **input -> imap -> delete: yes**, because all old reports should
  be deleted from the source

* Set **merge_reports: no** (do not merge any reports, use as-is)

* Execute dmarc-report-converter every day (add daily crontab job or
  [systemd timer](#running-daily-with-systemd))

* Use **{{ .ID }}** or **{{ .TodayID }}** shortcut in **output -> file**

Weekly or monthly reports
-------------------------

Many providers send reports to your email address every day. If you want to make weekly or monthly
reports:

* Set **input -> delete: yes** and **input -> imap -> delete: yes**, because all old reports should
  be deleted from the source

* Set **merge_reports: yes**, because all similar reports should be merged

* Execute dmarc-report-converter every **week** / **month** (add weekly / monthly crontab job or
  systemd timer)

* Use **{{ .TodayID }}** shortcut in **output -> file**, if you want to create output file with
  current date in filename (instead of begin report date).

Reports for several periods
---------------------------

If you want to keep all received reports in one directory and generate daily, weekly, monthly, etc
reports from it, add **periods** section:

```yaml
input:
  dir: "/opt/dmarc-report-converter/data/"
  delete: no
  imap:
    server: "imap.example.com:993"
    username: "dmarc@example.com"
    password: "password"
    mailbox: "inbox"
    delete: yes

output:
  file: '/var/www/html/dmarc/{{ .Period }}/{{ .PolicyPublished.Domain }}/{{ .ReportMetadata.OrgName }}!{{ .ReportMetadata.Email }}!{{ .ReportMetadata.DateRange.Begin.UTC.Format "2006-01-02" }}.html'
  clean_dir: "/var/www/html/dmarc/{{ .Period }}"
  format: "html"
  assets_path: "/dmarc-assets"

lookup_addr: yes
merge_reports: yes

periods:
  - name: "today"
    days: 1
  - name: "7days"
    days: 7
  - name: "30days"
    days: 30
  - name: "365days"
    days: 365
  - name: "alltime"
```

and execute dmarc-report-converter every day, for example with
[systemd timer](#running-daily-with-systemd). Every input file is read only once, even if it is used
for several periods.

* A period is selected by the end of the report date range. Most providers send a report after the end
  of the day (UTC) it covers, so `days: 1` is usually the previous UTC day. Reports which arrive
  later than one day after their end are not included in `days: 1`, but are included in longer
  periods. Don't run dmarc-report-converter right after midnight UTC, because most reports for the
  previous day are not received yet

* **input -> delete** must be *no*, because input files are needed for the next run

* If nothing was fetched from the IMAP server, or it is not available, reports are generated from the
  existing files. In the second case exit code is 1

Building from sources
---------------------

1. Install go compiler and building tools:

   ```bash
   # debian/ubuntu
   sudo apt-get install golang-go make git tar

   # centos/fedora, enable epel-release repo first
   sudo yum install epel-release
   sudo yum install golang make git tar
   ```

   or follow [official instruction](https://golang.org/dl/)

2. Download sources:

   ```bash
   git clone https://github.com/tierpod/dmarc-report-converter.git
   ```

3. Build binary and create installation archive:

   ```bash
   cd dmarc-report-converter
   make release
   ```

4. Installation archive will be places inside _dist_ directory. Also, if you want to test
   dmarc-report-converter without installation, you can execute:

   ```bash
   ./bin/dmarc-report-converter -config /path/to/config.yaml
   ```

Thanks
------

* [bootstrap](https://getbootstrap.com/)
* [jquery](http://jquery.com/)
* [ChartJS](http://chartjs.org/)
* [golang emersion packages](https://github.com/emersion) (go-imap, go-message, go-sasl, go-textwrapper)

And we have a lot of [contributors](https://github.com/tierpod/dmarc-report-converter/graphs/contributors)!

[1]: https://github.com/NixOS/nixpkgs/blob/master/pkgs/by-name/dm/dmarc-report-converter/package.nix
