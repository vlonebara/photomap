-- name: GetAdministrator :one
SELECT * FROM users WHERE id=(SELECT user_id FROM administrator_identity WHERE id=1);

-- name: CreateAdministrator :exec
INSERT INTO users (name, email, password_hash, role)
VALUES (?, ?, ?, 'admin');

-- name: UpdateAdministrator :exec
UPDATE users SET name = ?, email = ?, password_hash = ?, role = 'admin'
WHERE id = ?;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = ?;

-- name: BindAdministrator :exec
INSERT INTO administrator_identity(id,user_id) VALUES(1,?) ON CONFLICT(id) DO NOTHING;
