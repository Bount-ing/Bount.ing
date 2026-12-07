#!/bin/sh
# Sign-up, consent, funnel and import counts, read on the box:
#   ssh <box> sh /opt/bounting/current/deploy/results.sh
set -eu
cd /opt/bounting/current/deploy
q() { docker compose --env-file /opt/bounting/.env exec -T db psql -U bounting -d bounting -At -F ' | ' -c "$1"; }
echo "== accounts (verified sign-ups) | ticked the work box | share"
q "SELECT count(*), count(work_optin_at), round(100.0 * count(work_optin_at) / nullif(count(*), 0)) || '%' FROM users"
echo "== accounts per day"; q "SELECT created_at::date, count(*) FROM users GROUP BY 1 ORDER BY 1 DESC LIMIT 14"
echo "== funnel per tag: visits | email | code sent | signed in | work box answered"
q "SELECT coalesce(nullif(ref,''),'(none)'), count(*), count(*) FILTER (WHERE screen_max >= 2), count(*) FILTER (WHERE screen_max >= 3), count(*) FILTER (WHERE screen_max >= 4), count(*) FILTER (WHERE screen_max >= 5) FROM visits GROUP BY 1 ORDER BY 2 DESC"
echo "== open missions per source"; q "SELECT source, count(*), count(*) FILTER (WHERE pays_cash) FROM missions WHERE closed_at IS NULL GROUP BY 1 ORDER BY 2 DESC"
echo "== last import per source | rows | closed | error"
q "SELECT DISTINCT ON (source) source, finished_at, rows_in, closed, error FROM import_runs ORDER BY source, finished_at DESC"
