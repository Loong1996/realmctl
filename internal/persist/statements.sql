-- Registered SQLite statements. Indented lines override only the preceding statement.
-- All parameters are positional. PostgreSQL numbering is applied at startup.

-- db_switch_job.go (same-site snapshot restore)
SELECT id,digest,body FROM api_keys ORDER BY rowid
DELETE FROM api_keys

-- meter_credit.go
SELECT k,v FROM kv WHERE k LIKE 'meter-credit/v1/holds/%'

-- management_relay_guards.go
DELETE FROM kv WHERE k IN (?,?) AND k LIKE 'management-relay/%'

-- assistant_query.go
SELECT COUNT(*), COUNT(*) FILTER(WHERE state='succeeded'), COUNT(*) FILTER(WHERE state='failed'), COUNT(*) FILTER(WHERE state='pending'), COUNT(*) FILTER(WHERE state='rolling_back') FROM (SELECT json_extract(CAST(body AS TEXT),'$.status') AS state FROM jobs ORDER BY revision DESC LIMIT 50)
  mysql SELECT COUNT(*),COUNT(CASE WHEN state='succeeded' THEN 1 END),COUNT(CASE WHEN state='failed' THEN 1 END),COUNT(CASE WHEN state='pending' THEN 1 END),COUNT(CASE WHEN state='rolling_back' THEN 1 END) FROM (SELECT JSON_UNQUOTE(JSON_EXTRACT(CONVERT(body USING utf8mb4),'$.status')) COLLATE utf8mb4_0900_bin AS state FROM jobs ORDER BY revision DESC LIMIT 50) recent
  postgres SELECT COUNT(*),COUNT(CASE WHEN state='succeeded' THEN 1 END),COUNT(CASE WHEN state='failed' THEN 1 END),COUNT(CASE WHEN state='pending' THEN 1 END),COUNT(CASE WHEN state='rolling_back' THEN 1 END) FROM (SELECT convert_from(body,'UTF8')::json->>'status' AS state FROM jobs ORDER BY revision DESC LIMIT 50) recent
SELECT COUNT(*),COALESCE(SUM(rx),0),COALESCE(SUM(tx),0),COALESCE(MAX(incomplete),0) FROM usage WHERE role='entry' AND day BETWEEN ? AND ?
  mysql SELECT COUNT(*),COALESCE(SUM(rx),0),COALESCE(SUM(tx),0),COALESCE(MAX(incomplete),0) FROM `usage` WHERE role='entry' AND day BETWEEN ? AND ?
SELECT revision FROM versions ORDER BY revision DESC LIMIT 1

-- commerce_reports.go
SELECT id,account,plan,kind,charged,expires,created,state,v FROM commerce_orders LEFT JOIN kv ON k='commerce-term/' || id WHERE ?='' OR account=? ORDER BY commerce_orders.rowid DESC LIMIT 200
  mysql SELECT id,account,plan,kind,charged,expires,created,state,v FROM commerce_orders LEFT JOIN kv ON k=CONCAT('commerce-term/',id) WHERE ?='' OR account=? ORDER BY commerce_orders.rowid DESC LIMIT 200
SELECT commerce_orders.rowid AS marker,id,account,plan,kind,charged,expires,created,state,v FROM commerce_orders LEFT JOIN kv ON k='commerce-term/' || id WHERE (?='' OR account=?) AND commerce_orders.rowid<? ORDER BY commerce_orders.rowid DESC LIMIT 51
  mysql SELECT commerce_orders.rowid AS marker,id,account,plan,kind,charged,expires,created,state,v FROM commerce_orders LEFT JOIN kv ON k=CONCAT('commerce-term/',id) WHERE (?='' OR account=?) AND commerce_orders.rowid<? ORDER BY commerce_orders.rowid DESC LIMIT 51
SELECT rowid AS marker,id,account,plan,kind,charged,expires,created,state FROM commerce_orders WHERE (?='' OR account=?) AND rowid<? ORDER BY rowid DESC LIMIT 51
SELECT seq AS marker,account,kind,delta,balance,note,at FROM commerce_ledger WHERE (?='' OR account=?) AND seq<? ORDER BY seq DESC LIMIT 51
SELECT at/86400 AS stamp,kind,COUNT(*),SUM(delta) FROM commerce_ledger WHERE at>=? AND at<? GROUP BY at/86400,kind ORDER BY stamp,kind
  mysql SELECT at DIV 86400 AS stamp,kind,COUNT(*),SUM(delta) FROM commerce_ledger WHERE at>=? AND at<? GROUP BY at DIV 86400,kind ORDER BY stamp,kind
SELECT service,SUM(rx),SUM(tx),MAX(incomplete) FROM usage WHERE role='entry' AND day BETWEEN ? AND ? GROUP BY service ORDER BY SUM(rx)+SUM(tx) DESC,service LIMIT 10
  mysql SELECT service,SUM(rx),SUM(tx),MAX(incomplete) FROM `usage` WHERE role='entry' AND day BETWEEN ? AND ? GROUP BY service ORDER BY SUM(rx)+SUM(tx) DESC,service LIMIT 10

-- application regression fixtures
SELECT remaining FROM commerce_codes
SELECT count(*) FROM commerce_orders
SELECT count(*) FROM commerce_ledger WHERE kind='order'
SELECT count(*) FROM commerce_subscriptions
SELECT count(*) FROM commerce_code_uses
SELECT count(*) FROM commerce_ledger WHERE kind='refund' AND delta=720

-- applications
SELECT count(*) FROM commerce_accounts
SELECT account,service FROM commerce_subscriptions UNION SELECT account,service FROM commerce_orders WHERE state='pending'

-- commerce.go
INSERT INTO commerce_accounts(id,email,password,enabled,invite,sponsor,created) VALUES(?,?,?,1,?,?,?)
INSERT INTO commerce_ledger(ref,account,kind,delta,balance,note,at) VALUES(?,?,?,?,?,?,?)
SELECT account,delta,kind,note FROM commerce_ledger WHERE ref=?
SELECT cents FROM commerce_accounts WHERE id=?
SELECT count(*) FROM commerce_accounts WHERE email=?
SELECT id FROM commerce_accounts WHERE invite=? AND enabled=1
UPDATE commerce_accounts SET cents=cents+? WHERE id=?

-- commerce_api.go
DELETE FROM commerce_grants WHERE account=? AND plan=?
DELETE FROM commerce_sessions WHERE account=?
INSERT OR IGNORE INTO commerce_grants VALUES(?,?)
  mysql INSERT INTO commerce_grants VALUES(?,?)
  postgres INSERT INTO commerce_grants VALUES(?,?) ON CONFLICT DO NOTHING
SELECT IFNULL(SUM(rx),0),IFNULL(SUM(tx),0) FROM usage WHERE role='entry' AND service=? AND day>=date('now','start of month')
  mysql SELECT IFNULL(SUM(rx),0),IFNULL(SUM(tx),0) FROM `usage` WHERE role='entry' AND service=? AND day>=DATE_FORMAT(UTC_DATE(),'%Y-%m-01')
  postgres SELECT COALESCE(SUM(rx),0),COALESCE(SUM(tx),0) FROM usage WHERE role='entry' AND service=? AND day>=to_char(CURRENT_TIMESTAMP AT TIME ZONE 'UTC','YYYY-MM-01')
SELECT account FROM commerce_tickets WHERE id=?
SELECT account,plan FROM commerce_grants
SELECT account,plan FROM commerce_grants WHERE account=?
SELECT account,plan,service,expires FROM commerce_subscriptions WHERE ?='' OR account=? ORDER BY expires DESC
SELECT account,plan,service,expires,v FROM commerce_subscriptions LEFT JOIN kv ON k='commerce-stamp/' || service WHERE ?='' OR account=? ORDER BY expires DESC
  mysql SELECT account,plan,service,expires,v FROM commerce_subscriptions LEFT JOIN kv ON k=CONCAT('commerce-stamp/',service) WHERE ?='' OR account=? ORDER BY expires DESC
SELECT service,expires,v FROM commerce_subscriptions LEFT JOIN kv ON k='commerce-stamp/' || service WHERE account=? AND plan=?
  mysql SELECT service,expires,v FROM commerce_subscriptions LEFT JOIN kv ON k=CONCAT('commerce-stamp/',service) WHERE account=? AND plan=?
SELECT actor,body,at FROM commerce_replies WHERE ticket=? ORDER BY seq
SELECT id,account,amount,state,created,updated FROM commerce_withdrawals WHERE ?='' OR account=? ORDER BY rowid DESC LIMIT 200
SELECT id,account,plan,kind,charged,expires,created,state FROM commerce_orders WHERE ?='' OR account=? ORDER BY rowid DESC LIMIT 200
SELECT id,account,subject,state,updated FROM commerce_tickets WHERE ?='' OR account=? ORDER BY updated DESC LIMIT 100
SELECT id,email,cents,invite, (SELECT count(*) FROM commerce_accounts WHERE sponsor=?) AS invitations, (SELECT IFNULL(SUM(delta),0) FROM commerce_ledger WHERE account=? AND kind IN ('commission','withdraw','release')) AS available_commission FROM commerce_accounts WHERE id=?
  postgres SELECT id,email,cents,invite, (SELECT count(*) FROM commerce_accounts WHERE sponsor=?) AS invitations, (SELECT COALESCE(SUM(delta),0) FROM commerce_ledger WHERE account=? AND kind IN ('commission','withdraw','release')) AS available_commission FROM commerce_accounts WHERE id=?
SELECT id,email,enabled,invite,sponsor,cents,created FROM commerce_accounts ORDER BY rowid DESC
SELECT id,enabled,body FROM commerce_plans WHERE ?='' OR enabled=1 AND (id IN (SELECT plan FROM commerce_grants WHERE account=?) OR json_extract(CAST(body AS TEXT),'$.public')=1) OR id IN (SELECT plan FROM commerce_subscriptions WHERE account=?) ORDER BY rowid DESC
  mysql SELECT id,enabled,body FROM commerce_plans WHERE ?='' OR enabled=1 AND (id IN (SELECT plan FROM commerce_grants WHERE account=?) OR JSON_UNQUOTE(JSON_EXTRACT(CONVERT(body USING utf8mb4),'$.public')) COLLATE utf8mb4_0900_bin='true') OR id IN (SELECT plan FROM commerce_subscriptions WHERE account=?) ORDER BY rowid DESC
  postgres SELECT id,enabled,body FROM commerce_plans WHERE ?='' OR enabled=1 AND (id IN (SELECT plan FROM commerce_grants WHERE account=?) OR convert_from(body,'UTF8')::json->>'public'='true') OR id IN (SELECT plan FROM commerce_subscriptions WHERE account=?) ORDER BY rowid DESC
SELECT id,kind,amount,remaining,expires,created FROM commerce_codes ORDER BY created DESC LIMIT 200
SELECT password FROM commerce_accounts WHERE id=?
SELECT seq,account,kind,delta,balance,note,at FROM commerce_ledger WHERE ?='' OR account=? ORDER BY seq DESC LIMIT 200
UPDATE commerce_accounts SET enabled=? WHERE id=?
UPDATE commerce_accounts SET password=? WHERE id=?
UPDATE commerce_codes SET expires=0 WHERE id=?
UPDATE commerce_plans SET enabled=? WHERE id=?

-- commerce_http.go
DELETE FROM commerce_sessions WHERE account=? AND rowid NOT IN (SELECT rowid FROM commerce_sessions WHERE account=? ORDER BY rowid DESC LIMIT 7)
  mysql DELETE FROM commerce_sessions WHERE account=? AND rowid NOT IN (SELECT rowid FROM (SELECT rowid FROM commerce_sessions WHERE account=? ORDER BY rowid DESC LIMIT 7) recent)
DELETE FROM commerce_sessions WHERE digest=?
DELETE FROM commerce_sessions WHERE expires<=?
INSERT INTO commerce_sessions VALUES(?,?,?)
  mysql INSERT INTO commerce_sessions(digest,account,expires) VALUES(?,?,?)
  postgres INSERT INTO commerce_sessions(digest,account,expires) VALUES(?,?,?)
SELECT a.id FROM commerce_sessions s JOIN commerce_accounts a ON a.id=s.account WHERE s.digest=? AND s.expires>? AND a.enabled=1
SELECT account FROM external_links WHERE provider=? AND subject=?
SELECT id,password,enabled FROM commerce_accounts WHERE email=?
SELECT password FROM commerce_accounts WHERE id=? AND enabled=1

-- commerce_orders.go
DELETE FROM commerce_code_uses WHERE ref=?
INSERT INTO commerce_orders(id,account,plan,service,kind,charged,expires,created,state,commission,digest) VALUES(?,?,?,?,?,?,?,?,?,?,?)
INSERT INTO commerce_plans VALUES(?,1,?)
  mysql INSERT INTO commerce_plans(id,enabled,body) VALUES(?,1,?)
  postgres INSERT INTO commerce_plans(id,enabled,body) VALUES(?,1,?)
INSERT INTO commerce_subscriptions VALUES(?,?,?,?) ON CONFLICT(account,plan) DO UPDATE SET service=excluded.service,expires=excluded.expires
  mysql INSERT INTO commerce_subscriptions VALUES(?,?,?,?) AS incoming ON DUPLICATE KEY UPDATE account=IF(commerce_subscriptions.account=incoming.account AND commerce_subscriptions.plan=incoming.plan,commerce_subscriptions.account,NULL),service=incoming.service,expires=incoming.expires
INSERT INTO jobs(id,body) VALUES(?,?)
  postgres INSERT INTO jobs(id,body) VALUES(?,?) RETURNING revision
SELECT body FROM commerce_plans WHERE id=?
SELECT body FROM jobs WHERE id=?
SELECT count(*) FROM commerce_grants WHERE account=? AND plan=?
SELECT count(*) FROM commerce_subscriptions WHERE plan=? AND expires>?
SELECT plan,count(*) FROM commerce_subscriptions WHERE expires>? GROUP BY plan
SELECT o.plan,count(*) FROM commerce_orders o WHERE o.state='pending' AND o.kind IN ('purchase','gift','renew') AND NOT EXISTS (SELECT 1 FROM commerce_subscriptions s WHERE s.account=o.account AND s.plan=o.plan AND s.expires>?) GROUP BY o.plan
UPDATE commerce_plans SET body=? WHERE id=?
SELECT digest,id,account,plan,service,kind,charged,expires,created,state,commission FROM commerce_orders WHERE id=?
SELECT enabled FROM commerce_plans WHERE id=?
SELECT enabled,sponsor FROM commerce_accounts WHERE id=?
SELECT id,account,plan,service,kind,charged,expires,created,state,commission FROM commerce_orders WHERE state='pending' ORDER BY rowid LIMIT 128
SELECT service,expires FROM commerce_subscriptions WHERE account=? AND plan=?
SELECT sponsor FROM commerce_accounts WHERE id=?
UPDATE commerce_codes SET remaining=remaining+1 WHERE id IN (SELECT coupon FROM commerce_code_uses WHERE ref=?)
UPDATE commerce_orders SET state=? WHERE id=? AND state='pending'

-- commerce_rewards.go
INSERT INTO commerce_codes VALUES(?,?,?,?,?,?,?)
INSERT INTO commerce_replies(ticket,actor,body,at) VALUES(?,?,?,?)
INSERT INTO commerce_tickets VALUES(?, ?, ?, 'open', ?)
INSERT INTO commerce_withdrawals VALUES(?,?,?,'pending',?,?)
  mysql INSERT INTO commerce_withdrawals(id,account,amount,state,created,updated) VALUES(?,?,?,'pending',?,?)
  postgres INSERT INTO commerce_withdrawals(id,account,amount,state,created,updated) VALUES(?,?,?,'pending',?,?)
INSERT OR IGNORE INTO commerce_code_uses(coupon,account,ref) VALUES(?,?,?)
  mysql INSERT INTO commerce_code_uses(coupon,account,ref) VALUES(?,?,?)
  postgres INSERT INTO commerce_code_uses(coupon,account,ref) VALUES(?,?,?) ON CONFLICT DO NOTHING
SELECT COUNT(*) FROM commerce_tickets WHERE account=? AND updated>?
SELECT IFNULL(SUM(delta),0) FROM commerce_ledger WHERE account=? AND kind IN ('commission','withdraw','release')
  postgres SELECT COALESCE(SUM(delta),0) FROM commerce_ledger WHERE account=? AND kind IN ('commission','withdraw','release')
SELECT account,amount,state FROM commerce_withdrawals WHERE id=?
SELECT account,state FROM commerce_tickets WHERE id=?
SELECT amount FROM commerce_withdrawals WHERE id=?
SELECT count(*) FROM commerce_ledger WHERE ref=?
SELECT count(*) FROM commerce_replies WHERE ticket=?
SELECT id,amount FROM commerce_codes WHERE digest=? AND kind=? AND remaining>0 AND expires>?
UPDATE commerce_codes SET remaining=remaining-1 WHERE id=?
UPDATE commerce_tickets SET state='closed',updated=? WHERE id=?
UPDATE commerce_tickets SET state=?,updated=? WHERE id=?
UPDATE commerce_withdrawals SET state=?,updated=? WHERE id=?

-- controller checks
SELECT body FROM assignments WHERE id='a'
INSERT INTO commerce_grants VALUES(?,?)
INSERT INTO kv VALUES('commerce-config',?)
SELECT count(*) FROM commerce_ledger WHERE account=? AND kind='payment'
SELECT invite FROM commerce_accounts WHERE id=?
UPDATE commerce_accounts SET enabled=0 WHERE id=?

-- ddns.go
DELETE FROM ddns WHERE id=?
INSERT INTO ddns VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body,name=excluded.name
  mysql INSERT INTO ddns(id,name,body) VALUES(?,?,?) AS incoming ON DUPLICATE KEY UPDATE id=IF(ddns.id=incoming.id,ddns.id,NULL),body=incoming.body,name=incoming.name
  postgres INSERT INTO ddns(id,name,body) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body,name=excluded.name
SELECT body FROM ddns
SELECT body FROM ddns ORDER BY rowid
SELECT body FROM ddns WHERE id=?

-- federation.go
INSERT INTO external_links(provider,subject,account) VALUES(?,?,?) ON CONFLICT DO NOTHING
  mysql INSERT INTO external_links(provider,subject,account) VALUES(?,?,?)
SELECT EXISTS(SELECT 1 FROM external_links WHERE provider=? AND account=?)
SELECT EXISTS(SELECT 1 FROM portal_totp WHERE account=?)

-- federation_factors.go
DELETE FROM commerce_sessions WHERE account=? AND digest<>?
DELETE FROM external_links WHERE account=? AND provider=?
DELETE FROM portal_totp WHERE account=?
INSERT INTO portal_totp(account,secret,recovery,last_step) VALUES(?,?,?,?) ON CONFLICT DO NOTHING
  mysql INSERT INTO portal_totp(account,secret,recovery,last_step) VALUES(?,?,?,?)
SELECT count(*) FROM portal_totp WHERE account=?
SELECT secret,recovery,last_step FROM portal_totp WHERE account=?
UPDATE portal_totp SET last_step=? WHERE account=? AND last_step<?
UPDATE portal_totp SET recovery=? WHERE account=? AND recovery=?

-- http.go
DELETE FROM api_keys WHERE id=?
INSERT INTO api_keys VALUES(?,?,?)
  mysql INSERT INTO api_keys(id,digest,body) VALUES(?,?,?)
  postgres INSERT INTO api_keys(id,digest,body) VALUES(?,?,?)
SELECT at,actor,action,object FROM events ORDER BY seq DESC LIMIT 200
SELECT body FROM api_keys WHERE digest=?

-- jobs.go
DELETE FROM kv WHERE k='deployment'
DELETE FROM kv WHERE k='deployment-progress'
SELECT id FROM nodes UNION SELECT id FROM assignments
INSERT INTO assignments VALUES(?,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body
  mysql INSERT INTO assignments VALUES(?,?) AS incoming ON DUPLICATE KEY UPDATE body=incoming.body
SELECT body FROM versions WHERE revision=?
SELECT count(*) FROM nodes WHERE id=?
UPDATE jobs SET body=? WHERE id=?

-- maintenance.go
SELECT count(*) FROM maintenance WHERE status='pending' AND expires>?
SELECT node FROM maintenance WHERE status='pending' AND expires>?
INSERT INTO maintenance(id,node,action,version,created,expires,status,request) VALUES(?,?,?,?,?,?,'pending',?)
SELECT id,node,action,version,created,expires,status,result FROM maintenance ORDER BY rowid DESC LIMIT 100
SELECT request FROM maintenance WHERE node=? AND status='pending' AND expires>?
UPDATE maintenance SET request=NULL,status='expired' WHERE status='pending' AND expires<=?
UPDATE maintenance SET request=NULL,status=?,result=? WHERE id=? AND node=? AND status='pending'

-- nodes.go
INSERT INTO nodes(id,token,expires,cert) VALUES(?,'',0,?)
INSERT INTO nodes(id,token,expires) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET token=excluded.token,expires=excluded.expires
  mysql INSERT INTO nodes(id,token,expires) VALUES(?,?,?) AS incoming ON DUPLICATE KEY UPDATE token=incoming.token,expires=incoming.expires
INSERT INTO usage VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(day,node,role,service,listener) DO UPDATE SET rx=rx+excluded.rx,tx=tx+excluded.tx,incomplete=max(incomplete,excluded.incomplete)
  mysql INSERT INTO `usage`(day,node,role,service,listener,rx,tx,incomplete) VALUES(?,?,?,?,?,?,?,?) AS incoming ON DUPLICATE KEY UPDATE rx=`usage`.rx+incoming.rx,tx=`usage`.tx+incoming.tx,incomplete=greatest(`usage`.incomplete,incoming.incomplete)
  postgres INSERT INTO usage(day,node,role,service,listener,rx,tx,incomplete) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(day,node,role,service,listener) DO UPDATE SET rx=usage.rx+excluded.rx,tx=usage.tx+excluded.tx,incomplete=GREATEST(usage.incomplete,excluded.incomplete)
INSERT OR IGNORE INTO batches VALUES(?,?,?,?)
  mysql INSERT INTO batches VALUES(?,?,?,?)
  postgres INSERT INTO batches VALUES(?,?,?,?) ON CONFLICT DO NOTHING
SELECT body FROM assignments WHERE id=?
SELECT cert FROM nodes WHERE id=?
SELECT digest FROM batches WHERE node=? AND id=?
SELECT token,expires,cert FROM nodes WHERE id=?
UPDATE nodes SET cert=? WHERE id=?
UPDATE nodes SET status=?, token='', expires=0 WHERE id=?

-- notifications.go
DELETE FROM kv WHERE k='notification-state'
DELETE FROM notice_log WHERE id<=(SELECT MAX(id)-1000 FROM notice_log)
  mysql DELETE FROM notice_log WHERE id<=(SELECT cutoff FROM (SELECT MAX(id)-1000 AS cutoff FROM notice_log) old_rows)
INSERT INTO notice_log(at,message,result) VALUES(?,?,?)
SELECT at,message,result FROM notice_log ORDER BY id DESC LIMIT 100

-- observe.go
DELETE FROM observe_samples WHERE node=? AND minute<=?
DELETE FROM observe_tasks WHERE created<? OR rowid IN (SELECT rowid FROM observe_tasks ORDER BY created DESC LIMIT -1 OFFSET 299)
  mysql DELETE FROM observe_tasks WHERE created<? OR rowid IN (SELECT rowid FROM (SELECT rowid FROM observe_tasks ORDER BY created DESC LIMIT 18446744073709551615 OFFSET 299) old_rows)
  postgres DELETE FROM observe_tasks WHERE created<? OR rowid IN (SELECT rowid FROM observe_tasks ORDER BY created DESC OFFSET 299)
INSERT INTO observe_tasks VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET active=excluded.active,body=excluded.body
  mysql INSERT INTO observe_tasks(id,created,active,body) VALUES(?,?,?,?) AS incoming ON DUPLICATE KEY UPDATE active=incoming.active,body=incoming.body
  postgres INSERT INTO observe_tasks(id,created,active,body) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET active=excluded.active,body=excluded.body
INSERT OR IGNORE INTO observe_samples VALUES(?,?,?)
  mysql INSERT INTO observe_samples VALUES(?,?,?)
  postgres INSERT INTO observe_samples VALUES(?,?,?) ON CONFLICT DO NOTHING
SELECT MAX(revision) FROM versions
SELECT body FROM observe_samples WHERE node=? AND minute>? ORDER BY minute
SELECT body FROM observe_tasks ORDER BY created DESC LIMIT 30
SELECT body FROM observe_tasks WHERE active=1 LIMIT 1
SELECT count(*) FROM observe_tasks WHERE created>?

-- observe_latency.go
DELETE FROM observe_latency WHERE created<? OR rowid IN (SELECT rowid FROM observe_latency ORDER BY rowid DESC LIMIT -1 OFFSET 12000)
  mysql DELETE FROM observe_latency WHERE created<? OR rowid IN (SELECT rowid FROM (SELECT rowid FROM observe_latency ORDER BY rowid DESC LIMIT 18446744073709551615 OFFSET 12000) old_rows)
  postgres DELETE FROM observe_latency WHERE created<? OR rowid IN (SELECT rowid FROM observe_latency ORDER BY rowid DESC OFFSET 12000)
DELETE FROM observe_schedule WHERE service=? AND entry=? AND kind=?
DELETE FROM observe_tasks WHERE created<? OR rowid IN (SELECT rowid FROM observe_tasks ORDER BY rowid DESC LIMIT -1 OFFSET 299)
  mysql DELETE FROM observe_tasks WHERE created<? OR rowid IN (SELECT rowid FROM (SELECT rowid FROM observe_tasks ORDER BY rowid DESC LIMIT 18446744073709551615 OFFSET 299) old_rows)
  postgres DELETE FROM observe_tasks WHERE created<? OR rowid IN (SELECT rowid FROM observe_tasks ORDER BY rowid DESC OFFSET 299)
INSERT INTO observe_schedule VALUES(?,?,?,?,?,?,'') ON CONFLICT(service,entry,kind) DO UPDATE SET signature=excluded.signature,minutes=excluded.minutes,next=excluded.next,reason=''
  mysql INSERT INTO observe_schedule(service,entry,kind,signature,minutes,next,reason) VALUES(?,?,?,?,?,?,'') AS incoming ON DUPLICATE KEY UPDATE signature=incoming.signature,minutes=incoming.minutes,next=incoming.next,reason=''
  postgres INSERT INTO observe_schedule(service,entry,kind,signature,minutes,next,reason) VALUES(?,?,?,?,?,?,'') ON CONFLICT(service,entry,kind) DO UPDATE SET signature=excluded.signature,minutes=excluded.minutes,next=excluded.next,reason=''
INSERT OR IGNORE INTO observe_latency VALUES(?,?,?,?,?,?,?)
  mysql INSERT INTO observe_latency(id,service,entry,kind,signature,created,body) VALUES(?,?,?,?,?,?,?)
  postgres INSERT INTO observe_latency(id,service,entry,kind,signature,created,body) VALUES(?,?,?,?,?,?,?) ON CONFLICT DO NOTHING
SELECT body FROM observe_latency WHERE service=? AND entry=? AND kind=? AND signature=? AND created>=? ORDER BY created DESC LIMIT ?
SELECT count(*) FROM observe_schedule WHERE NOT(service=? AND entry=? AND kind=?)
SELECT minutes,reason FROM observe_schedule WHERE service=? AND entry=? AND kind=? AND signature=?
SELECT service,entry,kind FROM observe_schedule LIMIT 20
SELECT service,entry,kind,signature,minutes FROM observe_schedule WHERE next<=? ORDER BY next,rowid LIMIT 1
UPDATE observe_schedule SET next=?,reason=? WHERE service=? AND entry=? AND kind=?

-- payments.go
INSERT INTO pay_orders(id,account,request,provider,merchant,live,cents,state,created) VALUES(?,?,?,?,?,?,?,'creating',?)
SELECT count(*) FROM pay_orders WHERE account=? AND created>?
SELECT count(*) FROM pay_orders WHERE provider=? AND transaction_id=?
SELECT id,cents,reference,merchant,state FROM pay_orders WHERE id=? AND account=? AND provider='paypal'
SELECT id,provider,cents FROM pay_orders WHERE account=? AND request=?
SELECT id,provider,live,cents,state,created,coalesce(settled,0),account,checkout,qr<>'',coalesce(transaction_id,''),merchant FROM pay_orders ORDER BY created DESC, rowid DESC LIMIT 100
SELECT id,provider,live,cents,state,created,coalesce(settled,0),account,checkout,qr<>'',coalesce(transaction_id,''),merchant FROM pay_orders WHERE account=? ORDER BY created DESC, rowid DESC LIMIT 100
SELECT merchant,account,provider,reference,state,cents,live,coalesce(transaction_id,'') FROM pay_orders WHERE id=?
SELECT qr,merchant FROM pay_orders WHERE id=? AND account=? AND provider='wechat' AND created>? AND state='pending'
UPDATE pay_orders SET state='error' WHERE id=? AND state='creating'
UPDATE pay_orders SET state='pending',checkout=?,qr=?,reference=? WHERE id=? AND state='creating'
UPDATE pay_orders SET state=?,settled=?,transaction_id=?,checkout='',qr='' WHERE id=?

-- plugins.go
DELETE FROM plugin_installed WHERE id=?
DELETE FROM plugin_plans WHERE plugin=? AND node=?
DELETE FROM plugin_sources WHERE id=?
INSERT INTO plugin_installed(id,body,enabled) VALUES(?,?,?)
INSERT INTO plugin_sources(id,body) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body
  mysql INSERT INTO plugin_sources(id,body) VALUES(?,?) AS incoming ON DUPLICATE KEY UPDATE body=incoming.body
SELECT body FROM plugin_sources WHERE id=?
SELECT body,enabled FROM plugin_installed WHERE id=?
SELECT count(*) FROM plugin_sources
UPDATE plugin_installed SET enabled=? WHERE id=?
UPDATE plugin_jobs SET status='cancelled' WHERE plugin=? AND status='pending' AND (?='' OR node=?)

-- plugins_jobs.go
INSERT INTO plugin_jobs(id,node,plugin,digest,status,created,expires,command) VALUES(?,?,?,?,'pending',?,?,?) ON CONFLICT DO NOTHING
  mysql INSERT INTO plugin_jobs(id,node,plugin,digest,status,created,expires,command) VALUES(?,?,?,?,'pending',?,?,?)
INSERT INTO plugin_plans(plugin,node,body) VALUES(?,?,?) ON CONFLICT(plugin,node) DO UPDATE SET body=excluded.body
  mysql INSERT INTO plugin_plans(plugin,node,body) VALUES(?,?,?) AS incoming ON DUPLICATE KEY UPDATE body=incoming.body
SELECT status,expires,receipt FROM plugin_jobs WHERE id=? AND plugin=?
SELECT plugin,digest,command FROM plugin_jobs WHERE node=? AND status='pending'
UPDATE plugin_jobs SET status='expired' WHERE status='pending' AND expires<=?
UPDATE plugin_jobs SET status=?,receipt=? WHERE id=? AND node=? AND status='pending'

-- plugins_store.go
SELECT at,actor,action,object FROM events WHERE action GLOB 'plugin_*' ORDER BY seq DESC LIMIT 100
  mysql SELECT at,actor,action,object FROM events WHERE LEFT(action,7)='plugin_' ORDER BY seq DESC LIMIT 100
  postgres SELECT at,actor,action,object FROM events WHERE LEFT(action,7)='plugin_' ORDER BY seq DESC LIMIT 100
SELECT body FROM plugin_plans ORDER BY plugin,node
SELECT body FROM plugin_sources ORDER BY id
SELECT plugin,digest,created,status,command,receipt FROM plugin_jobs ORDER BY rowid DESC LIMIT 100

-- store.go
DELETE FROM assignments WHERE id=?
DELETE FROM kv WHERE k=? AND k LIKE 'assignment-head/%'
DELETE FROM nodes WHERE id=?
INSERT INTO events(at,actor,action,object) VALUES(?,?,?,?)
INSERT INTO kv(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v
  mysql INSERT INTO kv(k,v) VALUES(?,?) AS incoming ON DUPLICATE KEY UPDATE v=incoming.v
INSERT INTO versions VALUES(?,?,?)
SELECT body FROM api_keys ORDER BY rowid DESC
SELECT body FROM jobs ORDER BY revision DESC LIMIT 50
SELECT body FROM versions ORDER BY revision DESC LIMIT 1
SELECT cert,status FROM nodes WHERE id=?
SELECT id,cert<>'',status FROM nodes
SELECT day,node,role,service,listener,rx,tx,incomplete FROM usage WHERE day=?
  mysql SELECT day,node,role,service,listener,rx,tx,incomplete FROM `usage` WHERE day=?
SELECT COUNT(*) FROM usage WHERE day>=date('now','-34 days')
  mysql SELECT COUNT(*) FROM `usage` WHERE day>=DATE_FORMAT(UTC_DATE()-INTERVAL 34 DAY,'%Y-%m-%d')
  postgres SELECT COUNT(*) FROM usage WHERE day>=to_char((CURRENT_TIMESTAMP AT TIME ZONE 'UTC')-INTERVAL '34 days','YYYY-MM-DD')
SELECT day,node,role,service,listener,rx,tx,incomplete FROM usage WHERE day>=date('now','-34 days') ORDER BY day DESC
  mysql SELECT day,node,role,service,listener,rx,tx,incomplete FROM `usage` WHERE day>=DATE_FORMAT(UTC_DATE()-INTERVAL 34 DAY,'%Y-%m-%d') ORDER BY day DESC
  postgres SELECT day,node,role,service,listener,rx,tx,incomplete FROM usage WHERE day>=to_char((CURRENT_TIMESTAMP AT TIME ZONE 'UTC')-INTERVAL '34 days','YYYY-MM-DD') ORDER BY day DESC
SELECT id FROM nodes
SELECT summary FROM versions ORDER BY revision DESC LIMIT 50
SELECT v FROM kv WHERE k=?
UPDATE maintenance SET request=NULL,status='revoked' WHERE node=? AND status='pending'
SELECT service,expires FROM commerce_subscriptions UNION ALL SELECT service,1 FROM commerce_orders WHERE state='pending'
SELECT (SELECT COALESCE(SUM(charged),0) FROM commerce_orders WHERE account=? AND state='pending') + (SELECT COALESCE(SUM(amount),0) FROM commerce_withdrawals WHERE account=? AND state='pending')
SELECT count(*) FROM commerce_orders WHERE state='pending' AND account=? AND plan=?
SAVEPOINT commerce_item
ROLLBACK TO SAVEPOINT commerce_item
RELEASE SAVEPOINT commerce_item
DELETE FROM kv WHERE k=? AND k LIKE 'commerce-retry/%'
SELECT id FROM commerce_orders WHERE state='pending' AND id>? ORDER BY id LIMIT 32
SELECT k FROM kv WHERE k LIKE 'commerce-retry/commission/%' AND k>? ORDER BY k LIMIT 32
SELECT DISTINCT service FROM commerce_orders WHERE kind='stop' AND state='completed'
SELECT day,node,service,listener,rx,tx,incomplete FROM usage WHERE role='entry' AND day BETWEEN ? AND ? ORDER BY day
  mysql SELECT day,node,service,listener,rx,tx,incomplete FROM `usage` WHERE role='entry' AND day BETWEEN ? AND ? ORDER BY day
SELECT day,node,rx,tx,incomplete FROM usage WHERE role='host' AND service='' AND day BETWEEN ? AND ?
  mysql SELECT day,node,rx,tx,incomplete FROM `usage` WHERE role='host' AND service='' AND day BETWEEN ? AND ?
SELECT expires FROM commerce_subscriptions WHERE account=?
SELECT count(*) FROM commerce_orders WHERE kind='renew'
SELECT count(*) FROM commerce_orders WHERE kind='renew' AND state='pending'
SELECT count(*) FROM commerce_ledger WHERE kind='refund' AND delta=90
SELECT count(*) FROM commerce_ledger WHERE kind='refund'
SELECT count(*) FROM commerce_ledger WHERE kind='order' AND account=?

-- extension 11
SELECT t.id,t.account,t.subject,t.state,t.updated,a.email FROM commerce_tickets t JOIN commerce_accounts a ON a.id=t.account LEFT JOIN kv ON k='ticket/v1/' || t.id WHERE (?='' OR t.account=?) AND (?='' OR lower(t.subject) LIKE lower(?) ESCAPE '!' OR lower(t.id) LIKE lower(?) ESCAPE '!' OR lower(a.email) LIKE lower(?) ESCAPE '!') AND (?='' OR t.state=?) AND (?='' OR COALESCE(json_extract(CAST(v AS TEXT),'$.Category'),'general')=?) AND (?='' OR COALESCE(json_extract(CAST(v AS TEXT),'$.Priority'),'normal')=?) AND (?='' OR COALESCE(json_extract(CAST(v AS TEXT),'$.Assignee'),'')=?) AND (?=0 OR (t.state<>? AND (SELECT count(*) FROM commerce_replies WHERE ticket=t.id)>COALESCE(CASE WHEN ?=1 THEN json_extract(CAST(v AS TEXT),'$.SeenAdmin') ELSE json_extract(CAST(v AS TEXT),'$.SeenUser') END,0))) ORDER BY t.updated DESC,t.id DESC LIMIT ? OFFSET ?
  mysql SELECT t.id,t.account,t.subject,t.state,t.updated,a.email FROM commerce_tickets t JOIN commerce_accounts a ON a.id=t.account LEFT JOIN kv ON k=CONCAT('ticket/v1/',t.id) WHERE (?='' OR t.account=?) AND (?='' OR lower(t.subject) LIKE lower(?) ESCAPE '!' OR lower(t.id) LIKE lower(?) ESCAPE '!' OR lower(a.email) LIKE lower(?) ESCAPE '!') AND (?='' OR t.state=?) AND (?='' OR COALESCE(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(v USING utf8mb4),'$.Category')) COLLATE utf8mb4_0900_bin,'general')=?) AND (?='' OR COALESCE(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(v USING utf8mb4),'$.Priority')) COLLATE utf8mb4_0900_bin,'normal')=?) AND (?='' OR COALESCE(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(v USING utf8mb4),'$.Assignee')) COLLATE utf8mb4_0900_bin,'')=?) AND (?=0 OR (t.state<>? AND (SELECT count(*) FROM commerce_replies WHERE ticket=t.id)>COALESCE(CASE WHEN ?=1 THEN CAST(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(v USING utf8mb4),'$.SeenAdmin')) AS UNSIGNED) ELSE CAST(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(v USING utf8mb4),'$.SeenUser')) AS UNSIGNED) END,0))) ORDER BY t.updated DESC,t.id DESC LIMIT ? OFFSET ?
  postgres SELECT t.id,t.account,t.subject,t.state,t.updated,a.email FROM commerce_tickets t JOIN commerce_accounts a ON a.id=t.account LEFT JOIN kv ON k='ticket/v1/' || t.id WHERE (?='' OR t.account=?) AND (?='' OR lower(t.subject) LIKE lower(?) ESCAPE '!' OR lower(t.id) LIKE lower(?) ESCAPE '!' OR lower(a.email) LIKE lower(?) ESCAPE '!') AND (?='' OR t.state=?) AND (?='' OR COALESCE((convert_from(v,'UTF8')::json->>'Category'),'general')=?) AND (?='' OR COALESCE((convert_from(v,'UTF8')::json->>'Priority'),'normal')=?) AND (?='' OR COALESCE((convert_from(v,'UTF8')::json->>'Assignee'),'')=?) AND (?=0 OR (t.state<>? AND (SELECT count(*) FROM commerce_replies WHERE ticket=t.id)>COALESCE(CASE WHEN ?=1 THEN (convert_from(v,'UTF8')::json->>'SeenAdmin')::integer ELSE (convert_from(v,'UTF8')::json->>'SeenUser')::integer END,0))) ORDER BY t.updated DESC,t.id DESC LIMIT ? OFFSET ?
DELETE FROM commerce_replies WHERE ticket=?
DELETE FROM commerce_tickets WHERE id=? AND state='closed'
SELECT t.id,t.account,t.subject,t.state,t.updated,a.email FROM commerce_tickets t JOIN commerce_accounts a ON a.id=t.account LEFT JOIN kv ON k='ticket/v1/' || t.id WHERE t.updated<? AND (?='' OR t.account=?) AND (?='' OR lower(t.subject) LIKE lower(?) ESCAPE '!' OR lower(t.id) LIKE lower(?) ESCAPE '!' OR lower(a.email) LIKE lower(?) ESCAPE '!') AND (?='' OR t.state=?) AND (?='' OR COALESCE(json_extract(CAST(v AS TEXT),'$.Category'),'general')=?) AND (?='' OR COALESCE(json_extract(CAST(v AS TEXT),'$.Priority'),'normal')=?) AND (?='' OR COALESCE(json_extract(CAST(v AS TEXT),'$.Assignee'),'')=?) AND (?=0 OR ((t.state<>? OR (t.state='open' AND json_extract(CAST(v AS TEXT),'$.UserEvent')=(SELECT count(*) FROM commerce_replies WHERE ticket=t.id))) AND (SELECT count(*) FROM commerce_replies WHERE ticket=t.id)>COALESCE(CASE WHEN ?=1 THEN json_extract(CAST(v AS TEXT),'$.SeenAdmin') ELSE json_extract(CAST(v AS TEXT),'$.SeenUser') END,0))) ORDER BY t.updated DESC,t.id DESC LIMIT ? OFFSET ?
  mysql SELECT t.id,t.account,t.subject,t.state,t.updated,a.email FROM commerce_tickets t JOIN commerce_accounts a ON a.id=t.account LEFT JOIN kv ON k=CONCAT('ticket/v1/',t.id) WHERE t.updated<? AND (?='' OR t.account=?) AND (?='' OR lower(t.subject) LIKE lower(?) ESCAPE '!' OR lower(t.id) LIKE lower(?) ESCAPE '!' OR lower(a.email) LIKE lower(?) ESCAPE '!') AND (?='' OR t.state=?) AND (?='' OR COALESCE(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(v USING utf8mb4),'$.Category')) COLLATE utf8mb4_0900_bin,'general')=?) AND (?='' OR COALESCE(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(v USING utf8mb4),'$.Priority')) COLLATE utf8mb4_0900_bin,'normal')=?) AND (?='' OR COALESCE(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(v USING utf8mb4),'$.Assignee')) COLLATE utf8mb4_0900_bin,'')=?) AND (?=0 OR ((t.state<>? OR (t.state='open' AND CAST(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(v USING utf8mb4),'$.UserEvent')) AS UNSIGNED)=(SELECT count(*) FROM commerce_replies WHERE ticket=t.id))) AND (SELECT count(*) FROM commerce_replies WHERE ticket=t.id)>COALESCE(CASE WHEN ?=1 THEN CAST(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(v USING utf8mb4),'$.SeenAdmin')) AS UNSIGNED) ELSE CAST(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(v USING utf8mb4),'$.SeenUser')) AS UNSIGNED) END,0))) ORDER BY t.updated DESC,t.id DESC LIMIT ? OFFSET ?
  postgres SELECT t.id,t.account,t.subject,t.state,t.updated,a.email FROM commerce_tickets t JOIN commerce_accounts a ON a.id=t.account LEFT JOIN kv ON k='ticket/v1/' || t.id WHERE t.updated<? AND (?='' OR t.account=?) AND (?='' OR lower(t.subject) LIKE lower(?) ESCAPE '!' OR lower(t.id) LIKE lower(?) ESCAPE '!' OR lower(a.email) LIKE lower(?) ESCAPE '!') AND (?='' OR t.state=?) AND (?='' OR COALESCE((convert_from(v,'UTF8')::json->>'Category'),'general')=?) AND (?='' OR COALESCE((convert_from(v,'UTF8')::json->>'Priority'),'normal')=?) AND (?='' OR COALESCE((convert_from(v,'UTF8')::json->>'Assignee'),'')=?) AND (?=0 OR ((t.state<>? OR (t.state='open' AND (convert_from(v,'UTF8')::json->>'UserEvent')::integer=(SELECT count(*) FROM commerce_replies WHERE ticket=t.id))) AND (SELECT count(*) FROM commerce_replies WHERE ticket=t.id)>COALESCE(CASE WHEN ?=1 THEN (convert_from(v,'UTF8')::json->>'SeenAdmin')::integer ELSE (convert_from(v,'UTF8')::json->>'SeenUser')::integer END,0))) ORDER BY t.updated DESC,t.id DESC LIMIT ? OFFSET ?

-- portal_ledger.go
SELECT COUNT(*) FROM commerce_orders WHERE account=? AND state='pending' AND rowid<=?
SELECT COUNT(*),COALESCE(MAX(rowid),0), COALESCE(SUM(CASE WHEN state='completed' THEN charged ELSE 0 END),0), COALESCE(SUM(CASE WHEN state='pending' THEN charged ELSE 0 END),0) FROM commerce_orders WHERE account=? AND created>=? AND created<? AND charged BETWEEN ? AND ? AND (?='' OR state=?)
SELECT commerce_orders.rowid,id,plan,kind,charged,created,expires,state,v FROM commerce_orders LEFT JOIN kv ON k='commerce-term/' || id WHERE account=? AND created>=? AND created<? AND charged BETWEEN ? AND ? AND (?='' OR state=?) AND commerce_orders.rowid<=? ORDER BY commerce_orders.rowid DESC LIMIT ?
  mysql SELECT commerce_orders.rowid,id,plan,kind,charged,created,expires,state,v FROM commerce_orders LEFT JOIN kv ON k=CONCAT('commerce-term/',id) WHERE account=? AND created>=? AND created<? AND charged BETWEEN ? AND ? AND (?='' OR state=?) AND commerce_orders.rowid<=? ORDER BY commerce_orders.rowid DESC LIMIT ?
SELECT COUNT(*),COALESCE(MAX(seq),0), COALESCE(SUM(CASE WHEN delta>0 THEN delta ELSE 0 END),0), COALESCE(SUM(CASE WHEN delta<0 THEN -delta ELSE 0 END),0) FROM commerce_ledger WHERE account=? AND at>=? AND at<? AND ABS(delta) BETWEEN ? AND ? AND delta BETWEEN ? AND ?
SELECT seq,kind,delta,balance,note,at FROM commerce_ledger WHERE account=? AND at>=? AND at<? AND ABS(delta) BETWEEN ? AND ? AND delta BETWEEN ? AND ? AND seq<=? ORDER BY seq DESC LIMIT ?

-- Portal verification and single-session policy
SELECT email,password FROM commerce_accounts WHERE id=? AND enabled=1
DELETE FROM commerce_sessions
UPDATE commerce_accounts SET email=? WHERE id=?
UPDATE nodes SET status=? WHERE id=?

-- C06-C09 account and direct checkout
SELECT id,cents FROM pay_orders WHERE live=1 AND state='paid' AND settled>=? AND settled<? ORDER BY rowid
SELECT id,provider,account,merchant,live,cents,state,created,coalesce(settled,0),reference,coalesce(transaction_id,'') FROM pay_orders WHERE id=?
SELECT qr,merchant,provider FROM pay_orders WHERE id=? AND account=? AND created>? AND state='pending'
SELECT rowid,id FROM pay_orders WHERE rowid>? AND created>=? AND state IN ('pending','cancelled','expired','error','creating') ORDER BY rowid LIMIT 64
SELECT id FROM pay_orders WHERE state IN ('pending','creating') AND created<=? ORDER BY created,rowid LIMIT 64
UPDATE pay_orders SET state=?,checkout='',qr='' WHERE id=? AND state=?
SELECT count(*) FROM commerce_orders WHERE state IN ('pending','awaiting') AND account=? AND plan=?
SELECT o.plan,count(*) FROM commerce_orders o WHERE o.state IN ('pending','awaiting') AND o.kind IN ('purchase','gift','renew','online','redeem') AND NOT EXISTS (SELECT 1 FROM commerce_subscriptions s WHERE s.account=o.account AND s.plan=o.plan AND s.expires>?) GROUP BY o.plan
UPDATE commerce_orders SET state=? WHERE id=? AND state='awaiting'
SELECT (SELECT COALESCE(SUM(charged),0) FROM commerce_orders WHERE account=? AND state='pending' AND kind<>'online') + (SELECT COALESCE(SUM(amount),0) FROM commerce_withdrawals WHERE account=? AND state='pending')
SELECT service,expires FROM commerce_subscriptions UNION ALL SELECT service,1 FROM commerce_orders WHERE state IN ('pending','awaiting')
SELECT id FROM commerce_orders WHERE state='awaiting' AND id>? ORDER BY id LIMIT 32
SELECT count(*) FROM commerce_code_uses WHERE coupon=? AND account=?
DELETE FROM kv WHERE k=?
SELECT day,node,listener,rx,tx,incomplete FROM usage WHERE (role='host' OR (role='transit' AND listener LIKE 'vendor/@%')) AND service='' AND day BETWEEN ? AND ?
  mysql SELECT day,node,listener,rx,tx,incomplete FROM `usage` WHERE (role='host' OR (role='transit' AND listener LIKE 'vendor/@%')) AND service='' AND day BETWEEN ? AND ?

-- C10 batch vouchers
SELECT id,kind,amount,remaining,expires,created FROM commerce_codes WHERE digest=?
SELECT id,kind,amount,remaining,expires,created FROM commerce_codes WHERE id=?
SELECT id,kind,amount,remaining,expires,created FROM commerce_codes WHERE created<? OR (created=? AND id<?) ORDER BY created DESC,id DESC LIMIT 512
SELECT ref FROM commerce_code_uses WHERE coupon=? AND account=?
SELECT day,service,SUM(rx),SUM(tx),MAX(incomplete) FROM usage WHERE role='entry' AND service LIKE 'ss-%' GROUP BY day,service ORDER BY day
  mysql SELECT day,service,SUM(rx),SUM(tx),MAX(incomplete) FROM `usage` WHERE role='entry' AND service LIKE 'ss-%' GROUP BY day,service ORDER BY day

-- C10 C11 C12 and downgrade preflight
SELECT id,enabled,body FROM commerce_plans ORDER BY id
SELECT count(*) FROM commerce_orders WHERE state IN ('pending','awaiting')
SELECT count(*) FROM commerce_orders WHERE plan=? AND state IN ('pending','awaiting')
SELECT account,service,expires FROM commerce_subscriptions WHERE plan=? AND expires>0 ORDER BY account
SELECT id FROM commerce_codes WHERE remaining>0 AND expires>?
SELECT id,cents,state,created FROM pay_orders WHERE live=1 AND (state IN ('pending','creating') OR (state IN ('cancelled','expired','error') AND created>=?))
SELECT id,cents FROM pay_orders WHERE live=1 AND state='paid' ORDER BY rowid
SELECT kind FROM commerce_orders WHERE service=? AND state='completed' AND kind IN ('gift','purchase','online','redeem') AND rowid>coalesce((SELECT max(rowid) FROM commerce_orders WHERE service=? AND kind='stop' AND state='completed'),0) ORDER BY rowid LIMIT 1
SELECT id,plan,service,state,created,expires FROM commerce_orders WHERE account=? AND kind='checkin' ORDER BY rowid DESC LIMIT 400
SELECT k FROM kv WHERE k LIKE 'selfservice/%' OR k LIKE 'commerce-effective/%' ORDER BY k
SELECT body FROM commerce_plans ORDER BY id

-- C15 historical first-order eligibility and bounded release queue
SELECT id FROM commerce_orders WHERE account=? AND kind='online' AND state='completed' ORDER BY rowid
SELECT k FROM kv WHERE k LIKE 'commerce/commission/due/%' AND k<? ORDER BY k LIMIT 64

-- C16 XLSX source scans
SELECT o.id,o.account,o.provider,o.live,o.cents,o.state,o.created,coalesce(o.settled,0),coalesce(o.transaction_id,''),d.v FROM pay_orders o LEFT JOIN kv d ON d.k='payment/detail/' || o.id WHERE (?='' OR o.account=?) AND coalesce(nullif(o.settled,0),o.created)>=? AND coalesce(nullif(o.settled,0),o.created)<? ORDER BY o.rowid
  mysql SELECT o.id,o.account,o.provider,o.live,o.cents,o.state,o.created,coalesce(o.settled,0),coalesce(o.transaction_id,''),d.v FROM pay_orders o LEFT JOIN kv d ON d.k=CONCAT('payment/detail/',o.id) WHERE (?='' OR o.account=?) AND coalesce(nullif(o.settled,0),o.created)>=? AND coalesce(nullif(o.settled,0),o.created)<? ORDER BY o.rowid
SELECT seq,account,ref,kind,delta,balance,note,at FROM commerce_ledger WHERE (?='' OR account=?) AND at>=? AND at<? ORDER BY seq
SELECT o.id,o.account,o.plan,o.service,o.kind,o.charged,o.expires,o.created,o.state,p.v,t.v FROM commerce_orders o LEFT JOIN kv p ON p.k='payment/order/' || o.id LEFT JOIN kv t ON t.k='commerce-term/' || o.id WHERE (?='' OR o.account=?) AND o.created>=? AND o.created<? ORDER BY o.rowid
  mysql SELECT o.id,o.account,o.plan,o.service,o.kind,o.charged,o.expires,o.created,o.state,p.v,t.v FROM commerce_orders o LEFT JOIN kv p ON p.k=CONCAT('payment/order/',o.id) LEFT JOIN kv t ON t.k=CONCAT('commerce-term/',o.id) WHERE (?='' OR o.account=?) AND o.created>=? AND o.created<? ORDER BY o.rowid
SELECT v FROM kv WHERE k LIKE 'commerce/commission/ledger/%' ORDER BY k
SELECT status,expires FROM maintenance WHERE id=? AND node=?
SELECT id,email,enabled,cents FROM commerce_accounts WHERE id=? OR email=? ORDER BY id LIMIT 2
SELECT id,email,enabled,cents FROM commerce_accounts ORDER BY id LIMIT ? OFFSET ?
SELECT id,body,enabled FROM commerce_plans ORDER BY id LIMIT ? OFFSET ?

-- D03 snapshot readers and merge writes
SELECT provider,subject,account FROM external_links ORDER BY provider,subject
SELECT id,email,enabled,sponsor,cents,created FROM commerce_accounts ORDER BY rowid
SELECT id,account,plan,service,kind,charged,expires,created,state,commission FROM commerce_orders ORDER BY rowid
SELECT id,account,provider,merchant,live,cents,state,created,coalesce(settled,0),coalesce(transaction_id,'') FROM pay_orders ORDER BY rowid
SELECT id,account,cents,state,merchant,live FROM pay_orders WHERE provider=? AND transaction_id=?
SELECT seq,account,ref,kind,delta,balance,note,at FROM commerce_ledger ORDER BY seq
SELECT id,account,amount,state,created,updated FROM commerce_withdrawals ORDER BY rowid
SELECT id,account,subject,state,updated FROM commerce_tickets ORDER BY id
SELECT seq,ticket,actor,body,at FROM commerce_replies ORDER BY seq
SELECT day,node,role,service,listener,rx,tx,incomplete FROM usage ORDER BY day,node,role,service,listener
  mysql SELECT day,node,role,service,listener,rx,tx,incomplete FROM `usage` ORDER BY day,node,role,service,listener
SELECT service,entry,kind,minutes FROM observe_schedule ORDER BY service,entry,kind
SELECT revision,summary FROM versions ORDER BY revision
SELECT seq,at,actor,action,object FROM events ORDER BY seq
SELECT account,plan FROM commerce_grants ORDER BY account,plan
SELECT account,plan,service,expires FROM commerce_subscriptions ORDER BY account,plan
INSERT INTO commerce_accounts(id,email,password,enabled,invite,sponsor,created) VALUES(?,?,?,0,?,?,?)
INSERT INTO commerce_plans(id,enabled,body) VALUES(?,0,?)
INSERT INTO commerce_subscriptions(account,plan,service,expires) VALUES(?,?,?,?)
INSERT INTO commerce_tickets(id,account,subject,state,updated) VALUES(?,?,?,?,?)
INSERT INTO commerce_withdrawals(id,account,amount,state,created,updated) VALUES(?,?,?,?,?,?)
INSERT INTO pay_orders(id,account,request,provider,merchant,live,cents,state,created,settled,transaction_id) VALUES(?,?,?,?,?,?,?,?,?,?,?)
SELECT count(*) FROM commerce_tickets WHERE id=?
SELECT count(*) FROM pay_orders WHERE id=?
SELECT count(*) FROM commerce_orders WHERE id=?
SELECT count(*) FROM commerce_plans WHERE id=?
SELECT count(*) FROM commerce_accounts WHERE id=?
SELECT count(*) FROM commerce_withdrawals WHERE id=?
SELECT COALESCE(MAX(seq),0) FROM commerce_ledger WHERE account=?
SELECT COUNT(*),COALESCE(SUM(CASE WHEN delta>0 THEN delta ELSE 0 END),0),COALESCE(SUM(CASE WHEN delta<0 THEN -delta ELSE 0 END),0) FROM commerce_ledger WHERE account=?
SELECT v FROM kv WHERE k >= ? AND k < ?

SELECT created,rowid FROM pay_orders WHERE id=? AND (?='' OR account=?)
SELECT id,provider,live,cents,state,created,coalesce(settled,0),account,checkout,qr<>'',coalesce(transaction_id,''),merchant FROM pay_orders WHERE (?='' OR account=?) AND (?='' OR id=?) AND (created<? OR (created=? AND rowid<?)) ORDER BY created DESC, rowid DESC LIMIT 101

-- payments.go, payments_deadlines.go, payments_merchants.go
SELECT qr,checkout FROM pay_orders WHERE id=? AND account=? AND state='pending'
SELECT merchant,account,provider,reference,state,cents,live,coalesce(transaction_id,''),created FROM pay_orders WHERE id=?
SELECT id,cents,reference,merchant,state,created FROM pay_orders WHERE id=? AND account=? AND provider='paypal'
SELECT count(*) FROM pay_orders WHERE account=? AND state IN ('creating','pending')
SELECT rowid,id FROM pay_orders WHERE rowid>? AND state IN ('pending','creating') AND created<=? ORDER BY rowid LIMIT 128
SELECT count(*) FROM pay_orders WHERE provider=? AND live=1 AND (state IN ('pending','creating') OR (state IN ('error','expired','cancelled') AND created>=?))

-- commerce_codes_discount.go, commerce_renewals_grants.go
UPDATE commerce_codes SET remaining=remaining+1 WHERE id=?
SELECT id,plan,service,state,created,expires FROM commerce_orders WHERE account=? AND kind IN ('pack','admin_pack') ORDER BY rowid DESC LIMIT 400

-- mobile_customer.go
SELECT service,expires FROM commerce_subscriptions WHERE account=? AND expires>? ORDER BY expires

-- commerce_inventory.go
SELECT o.plan,count(*) FROM commerce_orders o WHERE o.state IN ('pending','awaiting') AND o.kind IN ('purchase','gift','renew','online','redeem','contract') AND NOT EXISTS (SELECT 1 FROM commerce_subscriptions s WHERE s.account=o.account AND s.plan=o.plan AND s.expires>?) GROUP BY o.plan

-- host_history.go
DELETE FROM observe_samples WHERE minute<=?

-- health_calendar.go, support_pack_logs.go
SELECT k FROM kv WHERE k LIKE 'quality/v1/%' AND k<? ORDER BY k LIMIT 512
SELECT id,cert,status FROM nodes WHERE cert<>''
SELECT id,cert FROM nodes WHERE cert<>''

-- customer_directory.go, customer_operations.go
SELECT id,email,enabled,cents,created FROM commerce_accounts WHERE id=?
SELECT a.id,a.email,a.enabled,a.cents,a.created,p.v,COUNT(*) OVER (),SUM(a.enabled) OVER (), (SELECT COALESCE(MAX(seq),0) FROM commerce_ledger WHERE account=a.id), EXISTS(SELECT 1 FROM commerce_subscriptions WHERE account=a.id AND expires>?) FROM commerce_accounts a LEFT JOIN kv p ON p.k='customer/profile/' || a.id WHERE (?=0 OR a.enabled=1) AND (?=0 OR a.cents>0) AND (?='' OR LOWER(a.id) LIKE ? ESCAPE '!' OR LOWER(a.email) LIKE ? ESCAPE '!' OR LOWER(json_extract(CAST(p.v AS TEXT),'$.name')) LIKE ? ESCAPE '!' OR LOWER(json_extract(CAST(p.v AS TEXT),'$.note')) LIKE ? ESCAPE '!') ORDER BY a.rowid DESC LIMIT ? OFFSET ?
  mysql SELECT a.id,a.email,a.enabled,a.cents,a.created,p.v,COUNT(*) OVER (),SUM(a.enabled) OVER (), (SELECT COALESCE(MAX(seq),0) FROM commerce_ledger WHERE account=a.id), EXISTS(SELECT 1 FROM commerce_subscriptions WHERE account=a.id AND expires>?) FROM commerce_accounts a LEFT JOIN kv p ON p.k=CONCAT('customer/profile/',a.id) WHERE (?=0 OR a.enabled=1) AND (?=0 OR a.cents>0) AND (?='' OR LOWER(a.id) LIKE ? ESCAPE '!' OR LOWER(a.email) LIKE ? ESCAPE '!' OR LOWER(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(p.v USING utf8mb4),'$.name'))) COLLATE utf8mb4_0900_bin LIKE ? ESCAPE '!' OR LOWER(JSON_UNQUOTE(JSON_EXTRACT(CONVERT(p.v USING utf8mb4),'$.note'))) COLLATE utf8mb4_0900_bin LIKE ? ESCAPE '!') ORDER BY a.rowid DESC LIMIT ? OFFSET ?
  postgres SELECT a.id,a.email,a.enabled,a.cents,a.created,p.v,COUNT(*) OVER (),SUM(a.enabled) OVER (), (SELECT COALESCE(MAX(seq),0) FROM commerce_ledger WHERE account=a.id), EXISTS(SELECT 1 FROM commerce_subscriptions WHERE account=a.id AND expires>?) FROM commerce_accounts a LEFT JOIN kv p ON p.k='customer/profile/' || a.id WHERE (?=0 OR a.enabled=1) AND (?=0 OR a.cents>0) AND (?='' OR LOWER(a.id) LIKE ? ESCAPE '!' OR LOWER(a.email) LIKE ? ESCAPE '!' OR LOWER(convert_from(p.v,'UTF8')::json->>'name') LIKE ? ESCAPE '!' OR LOWER(convert_from(p.v,'UTF8')::json->>'note') LIKE ? ESCAPE '!') ORDER BY a.rowid DESC LIMIT ? OFFSET ?
SELECT EXISTS(SELECT 1 FROM commerce_ledger WHERE account=?), EXISTS(SELECT 1 FROM commerce_orders WHERE account=?), EXISTS(SELECT 1 FROM commerce_withdrawals WHERE account=?), EXISTS(SELECT 1 FROM pay_orders WHERE account=?), EXISTS(SELECT 1 FROM commerce_code_uses WHERE account=?), EXISTS(SELECT 1 FROM commerce_grants WHERE account=?), EXISTS(SELECT 1 FROM commerce_subscriptions WHERE account=?), EXISTS(SELECT 1 FROM commerce_tickets WHERE account=?), EXISTS(SELECT 1 FROM commerce_accounts WHERE sponsor=?)
SELECT EXISTS(SELECT 1 FROM kv WHERE k NOT IN (?,?,?,?,?) AND (instr(k,?)>0 OR instr(CAST(v AS TEXT),?)>0))
  mysql SELECT EXISTS(SELECT 1 FROM kv WHERE k NOT IN (?,?,?,?,?) AND (instr(k,?)>0 OR instr(CONVERT(v USING utf8mb4),?)>0))
  postgres SELECT EXISTS(SELECT 1 FROM kv WHERE k NOT IN (?,?,?,?,?) AND (strpos(k,?)>0 OR strpos(convert_from(v,'UTF8'),?)>0))
DELETE FROM commerce_accounts WHERE id=? AND enabled=0 AND cents=0

-- assistant_details.go, assistant_business.go
SELECT id,email,enabled,cents FROM commerce_accounts WHERE ?='' OR id=? ORDER BY id
SELECT account,plan,service,expires FROM commerce_subscriptions WHERE ?='' OR account=? ORDER BY expires DESC,account,plan

-- Operator-authorized connection audit history
SELECT revision,summary FROM versions WHERE revision>? ORDER BY revision LIMIT 16
SELECT seq,at,actor,action,object FROM events WHERE seq>? ORDER BY seq LIMIT 500
SELECT coalesce(max(seq),0) FROM events
