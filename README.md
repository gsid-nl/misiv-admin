# Misiv admin

A web page that shows what a [Misiv server](https://github.com/gsid-nl/misiv-server) does: the mail
that comes in and goes out, what went to Junk or was refused, deliveries and logins, over the last
hour up to 90 days, for all domains or one. It also shows the queue: what waits to go out, who sends
most, and what the server could not take in, and it can try a message again or take it out. And
it shows the [LessorMQ](https://lessormq.dev) that the server sends through: what its queues did,
how long messages waited and ran, its workers and its failed messages, which it can try again or
delete, and it can pause a queue.

It runs next to the server, as its own small program, and gets everything from the administration
API of the server and from LessorMQ, with keys of its own. The browser never sees those keys: it
logs in to Misiv admin, which passes on what it asks. Of LessorMQ it passes on only the queues,
their history, workers and messages; not its keys or tenants.

## Installing

On the machine of the server, from the .deb (make deb):

```sh
apt install ./misiv-admin_VERSION_amd64.deb
sudo misiv-admin user:add guido
systemctl enable --now misiv-admin
```

The package makes the key for the API itself when misiv-server is on the machine. Otherwise make
one where the server is and put it in `/var/lib/misiv-admin/api-key`:

```sh
misiv-server key:add misiv-admin
```

The package makes the key for LessorMQ too, with the key that Misiv server sends with, and sets
`MISIV_ADMIN_APP_LESSORMQ_URL`. To do that later, give that key (`MISIV_LESSORMQ_KEY` of Misiv
server, or another one of its tenant with the scope admin):

```sh
sudo misiv-admin lessormq:key http://127.0.0.1:8099
```

The page is on `127.0.0.1:8094`, without TLS. From your own computer, through SSH:

```sh
ssh -L 8094:127.0.0.1:8094 mail.example.com
```

and then open http://localhost:8094. A web server with TLS in front of it works too, also in a
folder. It has to send `X-Real-IP`, which Misiv admin uses to slow down wrong passwords. With nginx:

```nginx
location = /misiv-admin {
    return 301 https://$host/misiv-admin/;
}
location ^~ /misiv-admin/ {
    proxy_pass http://127.0.0.1:8094/;
    proxy_set_header X-Real-IP $remote_addr;
}
```

## Settings

In `/etc/misiv-admin/misiv-admin.conf`, or in the environment:

| Setting | Default | |
|---|---|---|
| `MISIV_ADMIN_APP_LISTEN` | `127.0.0.1:8094` | where the page is |
| `MISIV_ADMIN_APP_API` | `http://127.0.0.1:8091` | the administration API of Misiv server |
| `MISIV_ADMIN_APP_KEY_FILE` | `DATA_DIR/api-key` | the file with the key for that API |
| `MISIV_ADMIN_APP_DATA_DIR` | `/var/lib/misiv-admin` | where the people who may log in are kept |
| `MISIV_ADMIN_APP_LESSORMQ_URL` | | LessorMQ; without it the page has no LessorMQ |
| `MISIV_ADMIN_APP_LESSORMQ_KEY_FILE` | `DATA_DIR/lessormq-key` | the file with a key of its tenant, with the scope admin |

## Who may log in

```sh
misiv-admin user:add NAME         add somebody; the password is asked, or made when you give none
misiv-admin user:password NAME    give somebody another password
misiv-admin user:remove NAME      remove somebody
misiv-admin user:list             who may log in
```

A change counts at once, also in the running program: who gets another password or is removed is
logged out. Passwords are kept as argon2id hashes. After 10 wrong passwords in a quarter of an hour
from one address, that address has to wait. A session ends after 2 hours without use, and after 24
hours in any case.

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Misiv admin is available under the [GNU Affero General Public License, version 3](LICENSE). A
commercial license is available from GSID for use without the AGPL's obligations, such as building
it into a closed product.

Contributions are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md). Because of the two licenses they
need a [Contributor License Agreement](CLA.md), which you sign in your first pull request. You keep
the copyright on your work, and it stays open source.

Copyright 2026 GSID.
