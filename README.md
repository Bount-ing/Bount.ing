# Bount.ing

Every public, funded security mission in one place.

**Status: v3 in progress.** `api/` imports the public bug bounty programs of HackerOne, Bugcrowd, Intigriti and YesWeHack every hour and serves them behind a sign-in by emailed code; `web/` is the site (Nuxt); `deploy/` ships both to a box whose Caddy imports site files. The spec is [docs/SPEC.md](docs/SPEC.md).

The v2 code (an open-source bounty marketplace) is in the git history. Its thesis stays in [docs/V2_THESIS.md](docs/V2_THESIS.md) and [docs/OPEN_QUESTIONS.md](docs/OPEN_QUESTIONS.md).

## Run it locally

```sh
cp .env.example .env          # set BOUNTING_SECRET: openssl rand -hex 32
docker compose up --build     # site on 127.0.0.1:8080; sign-in codes appear in the API log
```

Tests (the integration tests need a throwaway PostgreSQL; they drop every table):

```sh
cd api
go test ./...
BOUNTING_TEST_DATABASE_URL=postgres://user:pass@127.0.0.1:5432/scratch?sslmode=disable go test -p 1 ./...
```

## Deploy

```sh
BOUNTING_DEPLOY_VARS=<vars file> ansible-playbook -i <inventory file> deploy/deploy.yml
# with uv: uvx --from ansible-core ansible-playbook ...
```

Both files stay outside the repository (see the head of [deploy/deploy.yml](deploy/deploy.yml) for the settings). The playbook ships the committed tree only, creates the secrets on the first run, waits for the first import before opening the site, and removes its site file again if the proxy configuration does not validate. Counts on the box: `sh /opt/bounting/current/deploy/results.sh`.

Program data: HackerOne, Bugcrowd, Intigriti and YesWeHack, through [bounty-targets-data](https://github.com/arkadiyt/bounty-targets-data) (MIT). Each mission links back to its program on the platform.

---

## Original README

# Bount.ing

Bount.ing is a gamified platform designed to incentivize and reward open source contributions. By integrating game mechanics, Bount.ing aims to make contributing to open source projects more engaging and rewarding.

## Technologies Used
Frontend: Vue 3 (Vite)
Backend: Golang
Containerization: Docker Compose

## Getting Started
These instructions will help you get a copy of the project up and running on your local machine for development and testing purposes.

### Prerequisites
Make sure you have the following installed on your system:

- `docker`
- `docker-compose`

### Download the repo

```
git clone git@github.com:Bount-ing/Bount.ing.git &&
cd Bount.ing
```

### Set up Env

Fill the files in `api/.env` and `front/.env`

### Run the docker

`sudo docker-compose build  && sudo docker-compose up -d && sudo docker-compose logs -f`
