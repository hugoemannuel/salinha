package user

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"gin-quickstart/backend/internal/namestyle"
	"gin-quickstart/backend/internal/profiletheme"
	"gin-quickstart/backend/internal/relationship"
)

func TestCleanProfileTiraSoOQueFoiPedido(t *testing.T) {
	env := newProfileEnv(t)
	url := func(s string) *string { return &s }
	u := env.repo.users[otherID]
	u.AvatarURL, u.BannerURL, u.Bio, u.StatusText = url("/a.png"), url("/b.png"), "bio", "nota"

	if err := env.h.CleanProfile(context.Background(), otherID, Cleanup{Avatar: true, StatusText: true}); err != nil {
		t.Fatal(err)
	}
	if u.AvatarURL != nil || u.StatusText != "" || u.BannerURL == nil || u.Bio != "bio" {
		t.Fatalf("perfil = %+v", u)
	}
	if len(env.events.published) == 0 {
		t.Fatal("os outros aparelhos não souberam")
	}
	if err := env.h.CleanProfile(context.Background(), otherID, Cleanup{Banner: true, Bio: true}); err != nil {
		t.Fatal(err)
	}
	if u.BannerURL != nil || u.Bio != "" {
		t.Fatalf("perfil = %+v", u)
	}
	for _, c := range []Cleanup{{Avatar: true}, {Banner: true}, {Bio: true}} {
		if err := env.h.CleanProfile(context.Background(), "sumiu", c); !errors.Is(err, ErrUserNotFound) {
			t.Fatalf("%+v: erro = %v", c, err)
		}
	}
}

// Antes o perfil do banido respondia 404 e o cartão não abria; agora ele abre
// como "Conta banida", sem nada do que a pessoa pôs no perfil.
func TestPerfilBanidoApareceComoContaBanida(t *testing.T) {
	env := newProfileEnv(t)
	path := "/api/users/" + otherID + "/profile"
	url := "/foto.png"
	u := env.repo.users[otherID]
	u.AvatarURL, u.BannerURL, u.Bio, u.StatusText, u.Pronouns = &url, &url, "bio", "nota", "ela/dela"
	u.Links = []ProfileLink{{URL: "https://exemplo.com"}}
	env.h.SetBanned(func(_ context.Context, id string) (bool, error) { return id == otherID, nil })

	rec := env.do(t, http.MethodGet, path, nil, "")
	var got PublicProfile
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("banido = %d (%v)", rec.Code, err)
	}
	want := PublicProfile{ID: otherID, DisplayName: "Conta banida", Links: []ProfileLink{}, Status: "offline",
		NameStyle: namestyle.Default(), ProfileTheme: profiletheme.Default(), Relationship: relationship.None, CreatedAt: got.CreatedAt}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("perfil = %+v\nquer   = %+v", got, want)
	}

	env.h.SetBanned(func(context.Context, string) (bool, error) { return false, nil })
	if rec := env.do(t, http.MethodGet, path, nil, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"bio":"bio"`) {
		t.Fatalf("normal = %d %s", rec.Code, rec.Body)
	}
	env.h.SetBanned(func(context.Context, string) (bool, error) { return false, errors.New("banco fora") })
	if rec := env.do(t, http.MethodGet, path, nil, ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("sem saber se foi banido = %d", rec.Code)
	}
}

func TestSetDisplayName(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name        string
		userID      string
		raw         string
		want        string
		wantBefore  string
		wantChanged bool
		wantErr     error
	}{
		{"troca e tira espaços", otherID, "  Baal Novo  ", "Baal Novo", "Baal", true, nil},
		{"sem mudança quando igual", otherID, "Baal", "Baal", "Baal", false, nil},
		{"vazio", otherID, "   ", "", "", false, ErrNameEmpty},
		{"longo demais", otherID, "123456789012345678901234567890123", "", "", false, ErrNameTooLong},
		{"caractere invisível", otherID, "a\u200bb", "", "", false, ErrNameInvalidChars},
		{"conta inexistente", "sumiu", "Novo", "", "", false, ErrUserNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newProfileEnv(t)
			u, before, changed, err := env.h.service.SetDisplayName(ctx, tt.userID, tt.raw)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("erro = %v, quer %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				if len(env.events.published) != 0 {
					t.Error("não pode publicar quando falha")
				}
				return
			}
			if u.DisplayName != tt.want || before != tt.wantBefore || changed != tt.wantChanged {
				t.Fatalf("got (%q, before=%q, changed=%v), quer (%q, %q, %v)", u.DisplayName, before, changed, tt.want, tt.wantBefore, tt.wantChanged)
			}
			if tt.wantChanged {
				if len(env.events.published) != 1 || env.events.published[0].DisplayName != tt.want {
					t.Fatalf("eventos = %+v", env.events.published)
				}
			} else if len(env.events.published) != 0 {
				t.Fatalf("sem mudança não pode publicar: %+v", env.events.published)
			}
		})
	}
}
