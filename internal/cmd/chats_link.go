package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/lavr/express-botx/botx"
	"github.com/lavr/express-botx/internal/botapi"
	"github.com/lavr/express-botx/internal/config"
	vlog "github.com/lavr/express-botx/internal/log"
)

type chatLinkResult struct {
	ChatID string `json:"chat_id"`
	*botapi.ChatLink
}

type chatLinkFlags struct {
	config.Flags
	linkType string
	password string
	ttlText  string
}

func newChatLinkFlagSet(stderr io.Writer) (*flag.FlagSet, *chatLinkFlags) {
	fs := flag.NewFlagSet("chats create-link", flag.ContinueOnError)
	fs.SetOutput(stderr)
	flags := &chatLinkFlags{}
	globalFlags(fs, &flags.Flags)
	fs.StringVar(&flags.ChatID, "chat-id", "", "chat UUID or alias (required)")
	fs.StringVar(&flags.linkType, "link-type", "", "public, corporate, trusts or server (required)")
	fs.StringVar(&flags.password, "password", "", "optional invitation password (visible in shell history/process arguments)")
	fs.StringVar(&flags.ttlText, "ttl", "", "positive lifetime in seconds (omitted: permanent)")
	fs.Usage = func() {
		_, _ = fmt.Fprint(stderr, "Usage: express-botx chats create-link --chat-id <chat> --link-type <type> [options]\n\nCreate an invitation. The bot must be a chat administrator.\nPrints the URL, or JSON with --format json. Each invocation creates a new link.\nIf outcome_unknown is reported, do not retry automatically.\n\nOptions:\n")
		fs.PrintDefaults()
	}
	return fs, flags
}

// parseCommandVerbosity preserves value operands for chats create-link before
// applying the legacy verbosity extractor. Reuse actual flag definitions so
// --password -v is literal, while a separate -v still enables verbose logging.
// Other commands retain their existing parsing behavior.
func parseCommandVerbosity(args []string) (int, []string) {
	var command []int
	for i, arg := range args {
		if arg == "-v" || arg == "-vv" || arg == "-vvv" {
			continue
		}
		command = append(command, i)
		if len(command) == 2 {
			break
		}
	}
	if len(command) != 2 || args[command[0]] != "chats" || args[command[1]] != "create-link" {
		return vlog.ParseVerbosity(args)
	}
	start := command[1] + 1
	fs, _ := newChatLinkFlagSet(io.Discard)
	result := append([]string(nil), args[:start]...)
	for i := start; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			level, head := vlog.ParseVerbosity(result)
			return level, append(head, args[i:]...)
		}
		f := fs.Lookup(strings.TrimLeft(arg, "-"))
		if strings.HasPrefix(arg, "-") && !strings.Contains(arg, "=") && f != nil && i+1 < len(args) {
			b, boolean := f.Value.(interface{ IsBoolFlag() bool })
			if !boolean || !b.IsBoolFlag() {
				result = append(result, arg+"="+args[i+1])
				i++
				continue
			}
		}
		result = append(result, arg)
	}
	return vlog.ParseVerbosity(result)
}

func runChatsCreateLink(args []string, deps Deps) error {
	fs, opts := newChatLinkFlagSet(deps.Stderr)

	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	flags := opts.Flags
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
		n, err := strconv.ParseInt(opts.ttlText, 10, 64)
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
	req := &botapi.CreateChatLinkRequest{ChatID: cfg.ChatID, Link: botapi.ChatLinkOptions{LinkType: opts.linkType, LinkTTL: ttl}}
	if opts.password != "" {
		req.Link.AccessCode = &opts.password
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
