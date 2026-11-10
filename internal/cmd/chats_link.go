package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strconv"

	"github.com/lavr/express-botx/botx"
	"github.com/lavr/express-botx/internal/botapi"
	"github.com/lavr/express-botx/internal/config"
)

type chatLinkResult struct {
	ChatID string `json:"chat_id"`
	*botapi.ChatLink
}

func runChatsCreateLink(args []string, deps Deps) error {
	fs := flag.NewFlagSet("chats create-link", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	var flags config.Flags
	var typ, password, ttlText string
	globalFlags(fs, &flags)
	fs.StringVar(&flags.ChatID, "chat-id", "", "chat UUID or alias (required)")
	fs.StringVar(&typ, "link-type", "", "public, corporate, trusts or server (required)")
	fs.StringVar(&password, "password", "", "optional invitation password (visible in shell history/process arguments)")
	fs.StringVar(&ttlText, "ttl", "", "positive lifetime in seconds (omitted: permanent)")
	fs.Usage = func() {
		_, _ = fmt.Fprint(deps.Stderr, "Usage: express-botx chats create-link --chat-id <chat> --link-type <type> [options]\n\nCreate an invitation. The bot must be a chat administrator.\nPrints the URL, or JSON with --format json. Each invocation creates a new link.\nIf outcome_unknown is reported, do not retry automatically.\n\nOptions:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	applyVerboseFlag(flags)
	if fs.NArg() != 0 {
		return errors.New("chats create-link: unexpected positional arguments")
	}
	if flags.ChatID == "" {
		return errors.New("--chat-id is required")
	}
	// Parse lifetime separately so omitted and explicitly empty/zero differ.
	var ttl *int64
	var ttlSet bool
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "ttl" {
			ttlSet = true
		}
	})
	if ttlSet {
		n, err := strconv.ParseInt(ttlText, 10, 64)
		if err != nil || n <= 0 {
			return errors.New("--ttl must be a positive integer in seconds")
		}
		ttl = &n
	}
	cfg, err := config.Load(flags)
	if err != nil {
		return err
	}
	if err := cfg.RequireChatID(); err != nil {
		return err
	}
	if err := cfg.ValidateFormat(); err != nil {
		return err
	}
	req := &botapi.CreateChatLinkRequest{ChatID: cfg.ChatID, Link: botapi.ChatLinkOptions{LinkType: typ, LinkTTL: ttl}}
	if password != "" {
		req.Link.AccessCode = &password
	}
	if err := req.Validate(); err != nil {
		return err
	}
	tok, cache, err := authenticate(cfg)
	if err != nil {
		return botx.NewChatLinkAuthError(err)
	}
	client := botapi.NewClient(cfg.Host, tok, cfg.HTTPTimeout())
	result, err := client.CreateChatLink(context.Background(), req)
	// The token-mode client never retries. Only a proven 401 allows the
	// adapter to obtain a new token and repeat this mutation once.
	if errors.Is(err, botx.ErrUnauthorized) && cfg.BotSecret != "" {
		client.Token, err = refreshToken(cfg, cache)
		if err != nil {
			return botx.NewChatLinkAuthError(err)
		}
		result, err = client.CreateChatLink(context.Background(), req)
	}
	if err != nil {
		return err
	}
	if cfg.Format == "json" {
		return printOutput(deps.Stdout, cfg.Format, nil, chatLinkResult{ChatID: cfg.ChatID, ChatLink: result})
	}
	_, err = fmt.Fprintln(deps.Stdout, result.URL)
	return err
}
