package repository

import (
	"strings"
	"testing"

	"2026_2_PinPals/user_service/domain"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestBuildUpdateProfileQuery(t *testing.T) {
	name := "Alex"
	tag := "alex"
	description := "bio"
	avatar := "avatar.jpg"
	query, args := buildUpdateProfileQuery(7, &domain.UpdateProfileInput{
		Name: namePtr(name), UserTag: &tag,
		DescriptionSet: true, Description: &description,
		AvatarURLSet: true, AvatarURL: &avatar,
	})
	for _, fragment := range []string{"name = COALESCE($2", "user_tag = COALESCE($3", "description = CASE WHEN $4", "avatar_url = CASE WHEN $6", "birth_date = COALESCE($8", "WHERE user_id = $1"} {
		if !strings.Contains(query, fragment) {
			t.Fatalf("query does not contain %q: %s", fragment, query)
		}
	}
	if len(args) != 8 || args[0] != 7 || *args[1].(*string) != name || args[2] != &tag || args[4] != &description || args[6] != &avatar {
		t.Fatalf("unexpected args: %#v", args)
	}
}

func TestBuildUpdateProfileQueryNullableFields(t *testing.T) {
	query, args := buildUpdateProfileQuery(3, &domain.UpdateProfileInput{DescriptionSet: true, AvatarURLSet: true})
	if !strings.Contains(query, "description = CASE WHEN $4") || !strings.Contains(query, "avatar_url = CASE WHEN $6") {
		t.Fatalf("query=%s", query)
	}
	if len(args) != 8 || args[3] != true || args[4].(*string) != nil || args[5] != true || args[6].(*string) != nil {
		t.Fatalf("nullable args=%#v", args)
	}
}

func TestIsUserTagUniqueViolation(t *testing.T) {
	if !isUserTagUniqueViolation(&pgconn.PgError{Code: "23505", ConstraintName: userTagConstraint}) {
		t.Fatal("expected matching unique constraint")
	}
	if isUserTagUniqueViolation(&pgconn.PgError{Code: "23505", ConstraintName: "other_constraint"}) {
		t.Fatal("unexpected matching for another constraint")
	}
}

func namePtr(value string) *string { return &value }
