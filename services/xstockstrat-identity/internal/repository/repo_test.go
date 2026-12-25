package repository

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v4"

	"github.com/xstockstrat/identity/internal/testdata"
)

var (
	user     = testdata.UserRow()
	roles    = append(testdata.RolePointers("admin", "trader"), nil)
	subMilli = time.Date(2026, 12, 25, 7, 42, 43, 123456000, time.UTC)
	atMilli  = time.Date(2026, 12, 25, 7, 42, 43, 123000000, time.UTC)
	errBoom  = errors.New("boom")
	clientID = "oauthc_1"
	uri      = "https://app.example/cb"
)

func ptr[T any](v T) *T { return &v }

func newMock(t *testing.T) (pgxmock.PgxPoolIface, *Repo) {
	t.Helper()
	// Equal ignores whitespace only: the expected text is the statement the Node.js service ran.
	mock, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		mock.Close()
	})
	return mock, NewWithDB(mock)
}

const (
	sqlPasswordUser = `SELECT user_id, email, password_hash, roles, is_active FROM identity.users WHERE %s = $1`
	sqlInsertToken  = `INSERT INTO identity.refresh_tokens (user_id, token_hash, expires_at, client_id)
	       VALUES ($1, $2, NOW() + ($3 || ' seconds')::interval, $4)`
	sqlRevokeTokens = `UPDATE identity.refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`
	sqlClaimToken   = `UPDATE identity.refresh_tokens rt
         SET revoked_at = NOW()%s
         FROM identity.users u
         WHERE u.user_id = rt.user_id
           AND rt.token_hash = $1
           AND rt.revoked_at IS NULL
           AND rt.expires_at > NOW()
           AND u.is_active = true
         RETURNING rt.user_id, rt.client_id, u.email, u.roles`
	sqlClaimCode = `UPDATE identity.oauth_auth_codes SET consumed_at = NOW()
         WHERE code = $1 AND consumed_at IS NULL AND expires_at > NOW()
         RETURNING code`
	sqlMetadataColumns = `user_id, email, phone, display_name, metadata, metadata_updated_at`
	sqlUserColumns     = `user_id, email, roles, is_active, created_at`
	sqlInsertLink      = `INSERT INTO identity.external_identities (issuer, subject, user_id) VALUES ($1, $2, $3)`
	sqlLinkOwner       = `SELECT user_id FROM identity.external_identities WHERE issuer = $1 AND subject = $2`
)

// Each statement's text and arguments, with their Go types, and how its row is read back.
func TestQueries(t *testing.T) {
	metadataColumns := []string{"user_id", "email", "phone", "display_name", "metadata", "metadata_updated_at"}
	userColumns := []string{"user_id", "email", "roles", "is_active", "created_at"}
	userValues := []any{user.ID, user.Email, roles, true, subMilli}
	wantUser := UserRow{UserID: user.ID, Email: user.Email, Roles: roles, IsActive: true, CreatedAt: atMilli}
	passwordColumns := []string{"user_id", "email", "password_hash", "roles", "is_active"}
	wantPassword := &PasswordUser{UserID: user.ID, Email: user.Email, PasswordHash: "h", Roles: roles, IsActive: true}

	for _, tc := range []struct {
		name    string
		sql     string
		args    []any
		columns []string
		values  []any
		call    func(context.Context, *Repo) (any, error)
		want    any
	}{
		{
			"password user by email", fmt.Sprintf(sqlPasswordUser, "email"), []any{user.Email}, passwordColumns, []any{user.ID, user.Email, "h", roles, true},
			func(ctx context.Context, r *Repo) (any, error) { return r.PasswordUserByEmail(ctx, user.Email) }, wantPassword,
		},
		{
			"password user by id", fmt.Sprintf(sqlPasswordUser, "user_id"), []any{user.ID}, passwordColumns, []any{user.ID, user.Email, "h", roles, true},
			func(ctx context.Context, r *Repo) (any, error) { return r.PasswordUserByID(ctx, user.ID) }, wantPassword,
		},
		{
			"oauth client", `SELECT client_id, redirect_uris, client_name, created_at FROM identity.oauth_clients WHERE client_id = $1`,
			[]any{clientID}, []string{"client_id", "redirect_uris", "client_name", "created_at"}, []any{clientID, testdata.RolePointers(uri), (*string)(nil), subMilli},
			func(ctx context.Context, r *Repo) (any, error) { return r.OAuthClient(ctx, clientID) },
			&ClientRow{ClientID: clientID, RedirectURIs: testdata.RolePointers(uri), CreatedAt: atMilli},
		},
		{
			"redirect uris", `SELECT redirect_uris FROM identity.oauth_clients WHERE client_id = $1`,
			[]any{clientID}, []string{"redirect_uris"}, []any{testdata.RolePointers(uri)},
			func(ctx context.Context, r *Repo) (any, error) { return r.ClientRedirectURIs(ctx, clientID) }, testdata.RolePointers(uri),
		},
		{
			"auth code", `SELECT ac.client_id, ac.user_id, ac.redirect_uri, ac.code_challenge, ac.resource,
                ac.consumed_at, ac.expires_at, u.email, u.roles
         FROM identity.oauth_auth_codes ac
         JOIN identity.users u ON u.user_id = ac.user_id
         WHERE ac.code = $1`,
			[]any{"hash"}, []string{"client_id", "user_id", "redirect_uri", "code_challenge", "resource", "consumed_at", "expires_at", "email", "roles"},
			[]any{clientID, user.ID, uri, "ch", ptr("res"), ptr(subMilli), subMilli, user.Email, roles},
			func(ctx context.Context, r *Repo) (any, error) { return r.AuthCode(ctx, "hash") },
			&AuthCodeRow{ClientID: clientID, UserID: user.ID, RedirectURI: uri, CodeChallenge: "ch", Resource: ptr("res"), ConsumedAt: ptr(atMilli), ExpiresAt: atMilli, Email: user.Email, Roles: roles},
		},
		{
			"authorized apps", `SELECT rt.client_id,
                oc.client_name,
                oc.redirect_uris,
                MIN(rt.created_at)   AS authorized_at,
                MAX(rt.last_used_at) AS last_used_at
         FROM identity.refresh_tokens rt
         JOIN identity.oauth_clients oc ON oc.client_id = rt.client_id
         WHERE rt.user_id = $1
           AND rt.client_id IS NOT NULL
           AND rt.revoked_at IS NULL
           AND rt.expires_at > NOW()
         GROUP BY rt.client_id, oc.client_name, oc.redirect_uris`,
			[]any{user.ID}, []string{"client_id", "client_name", "redirect_uris", "authorized_at", "last_used_at"},
			[]any{clientID, ptr("App"), testdata.RolePointers(uri), subMilli, ptr(subMilli)},
			func(ctx context.Context, r *Repo) (any, error) { return r.AuthorizedApps(ctx, user.ID) },
			[]AppRow{{ClientID: clientID, ClientName: ptr("App"), RedirectURIs: testdata.RolePointers(uri), AuthorizedAt: atMilli, LastUsedAt: ptr(atMilli)}},
		},
		{
			"user metadata", `SELECT ` + sqlMetadataColumns + ` FROM identity.users WHERE user_id = $1`,
			[]any{user.ID}, metadataColumns, []any{user.ID, user.Email, (*string)(nil), ptr(""), []byte(`{"a": 1}`), (*time.Time)(nil)},
			func(ctx context.Context, r *Repo) (any, error) { return r.UserMetadata(ctx, user.ID) },
			&MetadataRow{UserID: user.ID, Email: user.Email, DisplayName: ptr(""), Metadata: []byte(`{"a": 1}`)},
		},
		{
			"update every metadata field", `UPDATE identity.users SET phone = $1, display_name = $2, metadata = $3, metadata_updated_at = NOW() WHERE user_id = $4 RETURNING ` + sqlMetadataColumns,
			[]any{"555", "", `{"a":1}`, user.ID}, metadataColumns, []any{user.ID, user.Email, ptr("555"), ptr(""), []byte(`{"a": 1}`), ptr(subMilli)},
			func(ctx context.Context, r *Repo) (any, error) {
				return r.UpdateUserMetadata(ctx, user.ID, ptr("555"), ptr(""), ptr(`{"a":1}`))
			},
			&MetadataRow{UserID: user.ID, Email: user.Email, Phone: ptr("555"), DisplayName: ptr(""), Metadata: []byte(`{"a": 1}`), UpdatedAt: ptr(atMilli)},
		},
		{
			"update one metadata field", `UPDATE identity.users SET display_name = $1, metadata_updated_at = NOW() WHERE user_id = $2 RETURNING ` + sqlMetadataColumns,
			[]any{"Ada", user.ID}, metadataColumns, []any{user.ID, user.Email, (*string)(nil), ptr("Ada"), []byte(`{}`), ptr(subMilli)},
			func(ctx context.Context, r *Repo) (any, error) {
				return r.UpdateUserMetadata(ctx, user.ID, nil, ptr("Ada"), nil)
			},
			&MetadataRow{UserID: user.ID, Email: user.Email, DisplayName: ptr("Ada"), Metadata: []byte(`{}`), UpdatedAt: ptr(atMilli)},
		},
		{
			"insert user", `INSERT INTO identity.users (email, password_hash, roles) VALUES ($1, $2, $3) RETURNING ` + sqlUserColumns,
			[]any{user.Email, "h", []string{"trader"}}, userColumns, userValues,
			func(ctx context.Context, r *Repo) (any, error) {
				return r.InsertUser(ctx, user.Email, "h", []string{"trader"})
			}, &wantUser,
		},
		{
			"list users", `SELECT ` + sqlUserColumns + ` FROM identity.users ORDER BY created_at`, nil, userColumns, userValues,
			func(ctx context.Context, r *Repo) (any, error) { return r.ListUsers(ctx) }, []UserRow{wantUser},
		},
		{
			"get user", `SELECT ` + sqlUserColumns + ` FROM identity.users WHERE user_id = $1`, []any{user.ID}, userColumns, userValues,
			func(ctx context.Context, r *Repo) (any, error) { return r.User(ctx, user.ID) }, &wantUser,
		},
		{
			"update password", `UPDATE identity.users SET password_hash = $1, updated_at = NOW() WHERE user_id = $2 RETURNING email`,
			[]any{"h", user.ID}, []string{"email"}, []any{user.Email},
			func(ctx context.Context, r *Repo) (any, error) { return r.UpdatePasswordHash(ctx, user.ID, "h") }, user.Email,
		},
		{
			"set roles", `UPDATE identity.users SET roles = $2::text[], updated_at = NOW()
           WHERE user_id = $1
             AND (
               $3 = true
               OR NOT ('admin' = ANY(roles))
               OR EXISTS (SELECT 1 FROM identity.users
                          WHERE user_id <> $1 AND is_active = true AND 'admin' = ANY(roles))
             )
         RETURNING ` + sqlUserColumns,
			[]any{user.ID, []string{}, false}, userColumns, userValues,
			func(ctx context.Context, r *Repo) (any, error) {
				return r.SetUserRoles(ctx, user.ID, []string{}, false)
			}, &wantUser,
		},
		{
			"set active", `UPDATE identity.users SET is_active = $2, updated_at = NOW()
           WHERE user_id = $1
             AND (
               $2 = true
               OR NOT ('admin' = ANY(roles))
               OR EXISTS (SELECT 1 FROM identity.users
                          WHERE user_id <> $1 AND is_active = true AND 'admin' = ANY(roles))
             )
         RETURNING ` + sqlUserColumns,
			[]any{user.ID, false}, userColumns, userValues,
			func(ctx context.Context, r *Repo) (any, error) { return r.SetUserActive(ctx, user.ID, false) }, &wantUser,
		},
		{
			"admin user ids", `SELECT user_id::text AS user_id FROM identity.users WHERE is_active = true AND 'admin' = ANY(roles)`,
			nil, []string{"user_id"}, []any{user.ID},
			func(ctx context.Context, r *Repo) (any, error) { return r.AdminUserIDs(ctx) }, []string{user.ID},
		},
		{
			"resolve external identity", `SELECT u.user_id, u.roles, u.is_active FROM identity.external_identities e
         JOIN identity.users u USING (user_id) WHERE e.issuer = $1 AND e.subject = $2`,
			[]any{"iss", "sub"}, []string{"user_id", "roles", "is_active"}, []any{user.ID, roles, false},
			func(ctx context.Context, r *Repo) (any, error) { return r.ResolveExternalIdentity(ctx, "iss", "sub") },
			&ExternalIdentityRow{UserID: user.ID, Roles: roles},
		},
		{
			"session user", `SELECT user_id, email, roles, is_active FROM identity.users WHERE user_id = $1`,
			[]any{user.ID}, []string{"user_id", "email", "roles", "is_active"}, []any{user.ID, user.Email, roles, true},
			func(ctx context.Context, r *Repo) (any, error) { return r.SessionUser(ctx, user.ID) },
			&SessionUserRow{UserID: user.ID, Email: user.Email, Roles: roles, IsActive: true},
		},
		{
			"link issuers", `SELECT issuer FROM identity.external_identities WHERE user_id = $1 ORDER BY issuer`,
			[]any{user.ID}, []string{"issuer"}, []any{"iss"},
			func(ctx context.Context, r *Repo) (any, error) { return r.LinkIssuers(ctx, user.ID) }, []string{"iss"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock, repo := newMock(t)
			mock.ExpectQuery(tc.sql).WithArgs(tc.args...).WillReturnRows(pgxmock.NewRows(tc.columns).AddRow(tc.values...))
			got, err := tc.call(context.Background(), repo)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v\nwant %+v", got, err, tc.want)
			}

			mock.ExpectQuery(tc.sql).WithArgs(tc.args...).WillReturnError(errBoom)
			if _, err := tc.call(context.Background(), repo); !errors.Is(err, errBoom) {
				t.Errorf("a failed query returned %v", err)
			}

			mock.ExpectQuery(tc.sql).WithArgs(tc.args...).WillReturnRows(pgxmock.NewRows(tc.columns))
			got, err = tc.call(context.Background(), repo)
			if v := reflect.ValueOf(got); tc.want != nil && reflect.TypeOf(tc.want).Kind() == reflect.Slice && tc.name != "redirect uris" {
				if err != nil || v.IsNil() || v.Len() != 0 {
					t.Errorf("an empty list = %#v, %v", got, err)
				}
			} else if !errors.Is(err, ErrNotFound) {
				t.Errorf("no row = %v, %v, want ErrNotFound", got, err)
			}
		})
	}
}

func TestStatements(t *testing.T) {
	for name, tc := range map[string]struct {
		sql  string
		args []any
		call func(context.Context, *Repo) error
	}{
		"insert refresh token": {
			sqlInsertToken, []any{user.ID, "hash", "2592000", (*string)(nil)},
			func(ctx context.Context, r *Repo) error {
				return r.InsertRefreshToken(ctx, user.ID, "hash", 2592000, nil)
			},
		},
		"revoke refresh tokens": {sqlRevokeTokens, []any{user.ID}, func(ctx context.Context, r *Repo) error { return r.RevokeRefreshTokens(ctx, user.ID) }},
		"insert named client": {
			`INSERT INTO identity.oauth_clients (client_id, redirect_uris, client_name) VALUES ($1, $2, $3)`, []any{clientID, []string{uri}, ptr("App")},
			func(ctx context.Context, r *Repo) error {
				return r.InsertOAuthClient(ctx, clientID, []string{uri}, "App")
			},
		},
		"insert unnamed client": {
			`INSERT INTO identity.oauth_clients (client_id, redirect_uris, client_name) VALUES ($1, $2, $3)`, []any{clientID, []string{uri}, (*string)(nil)},
			func(ctx context.Context, r *Repo) error {
				return r.InsertOAuthClient(ctx, clientID, []string{uri}, "")
			},
		},
		"insert auth code": {
			`INSERT INTO identity.oauth_auth_codes
           (code, client_id, user_id, redirect_uri, code_challenge, resource, expires_at)
         VALUES ($1, $2, $3, $4, $5, $6, NOW() + interval '60 seconds')`, []any{"hash", clientID, user.ID, uri, "ch", (*string)(nil)},
			func(ctx context.Context, r *Repo) error {
				return r.InsertAuthCode(ctx, NewAuthCode{CodeHash: "hash", ClientID: clientID, UserID: user.ID, RedirectURI: uri, CodeChallenge: "ch"})
			},
		},
		"revoke app": {
			`UPDATE identity.refresh_tokens SET revoked_at = NOW()
         WHERE user_id = $1 AND client_id = $2 AND revoked_at IS NULL`, []any{user.ID, clientID},
			func(ctx context.Context, r *Repo) error { return r.RevokeAuthorizedApp(ctx, user.ID, clientID) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			mock, repo := newMock(t)
			mock.ExpectExec(tc.sql).WithArgs(tc.args...).WillReturnResult(pgxmock.NewResult("X", 0))
			if err := tc.call(context.Background(), repo); err != nil {
				t.Errorf("zero rows must not be an error: %v", err)
			}
			mock.ExpectExec(tc.sql).WithArgs(tc.args...).WillReturnError(errBoom)
			if err := tc.call(context.Background(), repo); !errors.Is(err, errBoom) {
				t.Errorf("a failed statement returned %v", err)
			}
		})
	}
}

func TestUserExists(t *testing.T) {
	mock, repo := newMock(t)
	const sql = `SELECT 1 FROM identity.users WHERE user_id = $1`
	for rows, want := range map[int64]bool{1: true, 0: false} {
		mock.ExpectExec(sql).WithArgs(user.ID).WillReturnResult(pgxmock.NewResult("SELECT", rows))
		if got, err := repo.UserExists(context.Background(), user.ID); got != want || err != nil {
			t.Errorf("%d rows: %v, %v", rows, got, err)
		}
	}
}

// The successor is drawn only after a successful claim: a refused call reads no config and no randomness.
func successor(calls *int) Successor {
	return func() (string, int64) { *calls++; return "new-hash", 60 }
}

func TestRotateRefreshToken_ClaimAndSuccessorShareOneTransaction(t *testing.T) {
	columns := []string{"user_id", "client_id", "email", "roles"}
	for touch, claim := range map[bool]string{false: fmt.Sprintf(sqlClaimToken, ""), true: fmt.Sprintf(sqlClaimToken, ", last_used_at = NOW()")} {
		mock, repo := newMock(t)
		calls := 0
		mock.ExpectBegin()
		mock.ExpectQuery(claim).WithArgs("hash").WillReturnRows(pgxmock.NewRows(columns).AddRow(user.ID, &clientID, user.Email, roles))
		mock.ExpectExec(sqlInsertToken).WithArgs(user.ID, "new-hash", "60", &clientID).WillReturnResult(pgxmock.NewResult("INSERT", 1))
		mock.ExpectCommit()
		row, err := repo.RotateRefreshToken(context.Background(), "hash", touch, successor(&calls))
		if want := (&RotatedRow{UserID: user.ID, ClientID: &clientID, Email: user.Email, Roles: roles}); err != nil || !reflect.DeepEqual(row, want) || calls != 1 {
			t.Fatalf("rotated = %+v, %v after %d draws", row, err, calls)
		}

		mock.ExpectBegin()
		mock.ExpectQuery(claim).WithArgs("hash").WillReturnRows(pgxmock.NewRows(columns))
		mock.ExpectRollback()
		if row, err := repo.RotateRefreshToken(context.Background(), "hash", touch, successor(&calls)); row != nil || !errors.Is(err, ErrNotFound) || calls != 1 {
			t.Fatalf("nothing claimed = %+v, %v after %d draws", row, err, calls)
		}

		mock.ExpectBegin()
		mock.ExpectQuery(claim).WithArgs("hash").WillReturnRows(pgxmock.NewRows(columns).AddRow(user.ID, (*string)(nil), user.Email, roles))
		mock.ExpectExec(sqlInsertToken).WithArgs(user.ID, "new-hash", "60", (*string)(nil)).WillReturnError(errBoom)
		mock.ExpectRollback()
		if row, err := repo.RotateRefreshToken(context.Background(), "hash", touch, successor(&calls)); row != nil || !errors.Is(err, errBoom) {
			t.Fatalf("failed successor = %+v, %v", row, err)
		}
	}
}

func TestRedeemAuthCode_ClaimAndRefreshTokenShareOneTransaction(t *testing.T) {
	mock, repo := newMock(t)
	calls := 0
	redeem := func() error {
		return repo.RedeemAuthCode(context.Background(), "code-hash", user.ID, clientID, successor(&calls))
	}
	mock.ExpectBegin()
	mock.ExpectQuery(sqlClaimCode).WithArgs("code-hash").WillReturnRows(pgxmock.NewRows([]string{"code"}).AddRow("code-hash"))
	mock.ExpectExec(sqlInsertToken).WithArgs(user.ID, "new-hash", "60", &clientID).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()
	if err := redeem(); err != nil || calls != 1 {
		t.Fatalf("redeem = %v after %d draws", err, calls)
	}

	mock.ExpectBegin()
	mock.ExpectQuery(sqlClaimCode).WithArgs("code-hash").WillReturnRows(pgxmock.NewRows([]string{"code"}))
	mock.ExpectRollback()
	if err := redeem(); !errors.Is(err, ErrNotFound) || calls != 1 {
		t.Fatalf("a spent code = %v after %d draws", err, calls)
	}

	mock.ExpectBegin()
	mock.ExpectQuery(sqlClaimCode).WithArgs("code-hash").WillReturnRows(pgxmock.NewRows([]string{"code"}).AddRow("code-hash"))
	mock.ExpectExec(sqlInsertToken).WithArgs(user.ID, "new-hash", "60", &clientID).WillReturnError(errBoom)
	mock.ExpectRollback()
	if err := redeem(); !errors.Is(err, errBoom) {
		t.Fatalf("failed refresh token = %v", err)
	}

	mock.ExpectBegin().WillReturnError(errBoom)
	if err := redeem(); !errors.Is(err, errBoom) {
		t.Fatalf("no transaction = %v", err)
	}
}

func uniqueViolation(constraint string) error {
	return &pgconn.PgError{Severity: "ERROR", Code: "23505", ConstraintName: constraint, Message: "duplicate key"}
}

// AC-16: the refusal is decided by the violated constraint's name, then by the stored owner.
func TestInsertLink(t *testing.T) {
	const other = "9d1c7a52-0f0f-4b63-8a3b-3c1a2b7c9e44"
	type owner struct {
		id  string
		err error
	}
	for name, tc := range map[string]struct {
		inserts []error
		owners  []owner
		refusal string
		err     error
	}{
		"stored":                         {inserts: []error{nil}},
		"second subject of one issuer":   {inserts: []error{uniqueViolation("external_identities_issuer_user_key")}, refusal: "already linked to this issuer"},
		"linked to another account":      {inserts: []error{uniqueViolation("external_identities_pkey")}, owners: []owner{{id: other}}, refusal: "account already linked"},
		"linked to this account":         {inserts: []error{uniqueViolation("external_identities_pkey")}, owners: []owner{{id: user.ID}}, refusal: "already linked to this issuer"},
		"owner gone, second try stores":  {inserts: []error{uniqueViolation("external_identities_pkey"), nil}, owners: []owner{{}}},
		"owner gone twice":               {inserts: []error{uniqueViolation("external_identities_pkey"), uniqueViolation("external_identities_pkey")}, owners: []owner{{}, {}}, err: uniqueViolation("external_identities_pkey")},
		"an unknown constraint":          {inserts: []error{uniqueViolation("other_key")}, err: uniqueViolation("other_key")},
		"another error":                  {inserts: []error{errBoom}, err: errBoom},
		"the owner lookup fails":         {inserts: []error{uniqueViolation("external_identities_pkey")}, owners: []owner{{err: errBoom}}, err: errBoom},
		"second try, other constraint":   {inserts: []error{uniqueViolation("external_identities_pkey"), uniqueViolation("external_identities_issuer_user_key")}, owners: []owner{{}}, refusal: "already linked to this issuer"},
		"second try, owned by the other": {inserts: []error{uniqueViolation("external_identities_pkey"), uniqueViolation("external_identities_pkey")}, owners: []owner{{}, {id: other}}, refusal: "account already linked"},
	} {
		t.Run(name, func(t *testing.T) {
			mock, repo := newMock(t)
			for i, insertErr := range tc.inserts {
				insert := mock.ExpectExec(sqlInsertLink).WithArgs("iss", "sub", user.ID)
				if insertErr == nil {
					insert.WillReturnResult(pgxmock.NewResult("INSERT", 1))
				} else {
					insert.WillReturnError(insertErr)
				}
				if i < len(tc.owners) {
					lookup := mock.ExpectQuery(sqlLinkOwner).WithArgs("iss", "sub")
					rows := pgxmock.NewRows([]string{"user_id"})
					if tc.owners[i].id != "" {
						rows.AddRow(tc.owners[i].id)
					}
					if tc.owners[i].err != nil {
						lookup.WillReturnError(tc.owners[i].err)
					} else {
						lookup.WillReturnRows(rows)
					}
				}
			}
			refusal, err := repo.InsertLink(context.Background(), "iss", "sub", user.ID)
			if refusal != tc.refusal || (tc.err == nil) != (err == nil) || (tc.err != nil && err.Error() != tc.err.Error()) {
				t.Errorf("InsertLink = %q, %v, want %q, %v", refusal, err, tc.refusal, tc.err)
			}
		})
	}
}

func TestErrorHelpers(t *testing.T) {
	server := fmt.Errorf("wrapped: %w", &pgconn.PgError{Severity: "ERROR", Code: "22P02", Message: `invalid input syntax for type uuid: "x"`})
	if got := ErrorText(server); got != `invalid input syntax for type uuid: "x"` {
		t.Errorf("server error text = %q", got)
	}
	if got := ErrorText(errBoom); got != "boom" {
		t.Errorf("driver error text = %q", got)
	}
	check := &pgconn.PgError{Code: "23514"}
	if !IsCheckViolation(check) || IsUniqueViolation(check) || !IsUniqueViolation(uniqueViolation("k")) || IsCheckViolation(errBoom) || IsUniqueViolation(nil) {
		t.Error("the SQLSTATE predicates disagree with their codes")
	}
}
