-- name: GetAccount :one
SELECT u.id,u.name,u.email,u.role,coalesce(s.banned,0) AS banned,coalesce(s.deleted,0) AS deleted,coalesce(s.system,0) AS system
FROM users u LEFT JOIN account_state s ON s.user_id=u.id WHERE u.id=?;

-- name: ListAccounts :many
SELECT u.id,u.name,u.email,u.role,coalesce(s.banned,0) AS banned,coalesce(s.deleted,0) AS deleted,coalesce(s.system,0) AS system
FROM users u LEFT JOIN account_state s ON s.user_id=u.id
WHERE coalesce(s.deleted,0)=0 AND coalesce(s.system,0)=0
AND (sqlc.arg(search)='' OR CAST(u.id AS TEXT)=sqlc.arg(search)
OR instr(lower(u.name || ' ' || u.email),lower(sqlc.arg(search)))>0)
ORDER BY u.id DESC LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountActiveAdmins :one
SELECT count(*) FROM users u LEFT JOIN account_state s ON s.user_id=u.id
WHERE u.role='admin' AND coalesce(s.banned,0)=0 AND coalesce(s.deleted,0)=0;

-- name: SetAccountState :exec
INSERT INTO account_state(user_id,banned,deleted) VALUES(?,?,?)
ON CONFLICT(user_id) DO UPDATE SET banned=excluded.banned,deleted=excluded.deleted;

-- name: UpdateAccount :exec
UPDATE users SET name=?,email=?,role=? WHERE id=?;

-- name: CreateSystemAccount :one
INSERT INTO users(name,email,password_hash) VALUES('PhotoMap',?,'!system-disabled') RETURNING id;

-- name: GetSystemAccount :one
SELECT u.* FROM users u JOIN account_state s ON s.user_id=u.id WHERE s.system=1;

-- name: MarkSystemAccount :exec
INSERT INTO account_state(user_id,system) VALUES(?,1) ON CONFLICT(user_id) DO UPDATE SET system=1;

-- name: RecordPhotoTransfers :exec
INSERT INTO photo_transfers(photo_id,user_id) SELECT id,author_id FROM photos WHERE author_id=?;

-- name: TransferPhotos :exec
UPDATE photos SET author_id=? WHERE author_id=?;

-- name: ReturnPhotos :exec
UPDATE photos SET author_id=sqlc.arg(owner) WHERE author_id=sqlc.arg(system_id)
AND id IN (SELECT photo_id FROM photo_transfers WHERE user_id=sqlc.arg(owner));

-- name: DeletePhotoTransfers :exec
DELETE FROM photo_transfers WHERE user_id=?;

-- name: AnonymizeAccount :exec
UPDATE users SET name='Deleted user', email=?, password_hash='!deleted',role='user' WHERE id=?;

-- name: RecordAudit :exec
INSERT INTO audit_log(actor_id,target_id,action) VALUES(?,?,?);

-- name: ListAudit :many
SELECT * FROM audit_log ORDER BY id DESC LIMIT ? OFFSET ?;

-- name: IsEnvironmentAdministrator :one
SELECT EXISTS(SELECT 1 FROM administrator_identity WHERE user_id=?);

-- name: DeleteAccountStars :exec
DELETE FROM photo_stars WHERE user_id=?;

-- name: InvalidateAuthorRevision :exec
UPDATE map_state SET revision=revision+1 WHERE id=1
AND EXISTS(SELECT 1 FROM public_photos WHERE author_id=?);
