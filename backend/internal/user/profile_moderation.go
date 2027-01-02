package user

import (
	"context"

	"gin-quickstart/backend/internal/namestyle"
	"gin-quickstart/backend/internal/profiletheme"
	"gin-quickstart/backend/internal/relationship"
)

// O que o time da Salinha faz com um perfil denunciado (ADR 0132).

// SetBanned liga a consulta de quem foi banido.
func (h *ProfileHandler) SetBanned(fn func(ctx context.Context, userID string) (bool, error)) {
	h.service.banned = fn
}

// bannedName: o nome no cartão de uma conta banida.
const bannedName = "Conta banida"

func (s *ProfileService) isBanned(ctx context.Context, userID string) (bool, error) {
	if s.banned == nil {
		return false, nil
	}
	return s.banned(ctx, userID)
}

// bannedProfile: o que os outros veem de uma conta banida. Nada do que a pessoa
// pôs no perfil aparece, nem o motivo. Sem vínculo, o cartão também não mostra o
// @ nem os atalhos de mensagem e amizade.
func (u *User) bannedProfile() PublicProfile {
	blank := User{ID: u.ID, DisplayName: bannedName, NameStyle: namestyle.Default(), ProfileTheme: profiletheme.Default(), CreatedAt: u.CreatedAt}
	return forViewer(blank.Public("offline"), relationship.None)
}

// Cleanup: o que sai do perfil global. StatusText é a nota inteira, com a música.
type Cleanup struct{ Avatar, Banner, Bio, StatusText bool }

// CleanProfile tira os itens, avisa os outros aparelhos e apaga os arquivos que
// ninguém mais usa (a prova de uma denúncia conta como uso).
func (h *ProfileHandler) CleanProfile(ctx context.Context, userID string, c Cleanup) error {
	if c.Avatar {
		if err := h.cleanMedia(ctx, userID, h.service.SetAvatar); err != nil {
			return err
		}
	}
	if c.Banner {
		if err := h.cleanMedia(ctx, userID, h.service.SetBanner); err != nil {
			return err
		}
	}
	if c.StatusText {
		if err := h.cleanNoteMusic(ctx, userID); err != nil {
			return err
		}
	}
	if !c.Bio && !c.StatusText {
		return nil
	}
	u, err := h.service.repo.ClearTexts(ctx, userID, c.Bio, c.StatusText)
	if err != nil {
		return notFound(err)
	}
	h.service.publish(u)
	return nil
}

func (h *ProfileHandler) cleanMedia(ctx context.Context, userID string, set mediaSetter) error {
	_, old, err := set(ctx, userID, nil)
	if err != nil {
		return err
	}
	h.removeMedia(old)
	return nil
}

// ClearTexts esvazia a bio e/ou a nota.
func (r *Repository) ClearTexts(ctx context.Context, id string, bio, status bool) (*User, error) {
	return scanUser(r.db.QueryRow(ctx, `
		UPDATE users SET bio = CASE WHEN $2 THEN '' ELSE bio END,
			status_text = CASE WHEN $3 THEN '' ELSE status_text END, updated_at = NOW()
		WHERE id = $1 RETURNING `+userColumns, id, bio, status))
}
