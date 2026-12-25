package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tim-riep/pdx/msg"
	"github.com/tim-riep/pdx/sign"
)

// passwordEnv is the environment variable for the password of the key file.
// As a command line argument it would be visible in the process list.
const passwordEnv = "PDX_SIGN_PASSWORD"

// tokenEnv is the environment variable for the token of a signing service.
const tokenEnv = "PDX_SIGN_TOKEN"

// cmdSign signs a finished PDF according to PAdES via incremental update.
func cmdSign(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("o", "", "output file (default: input with the suffix -signed.pdf)")
	level := fs.String("level", string(sign.LevelB), "PAdES level: B-B, B-T, B-LT or B-LTA")
	signer := fs.String("signer", "", "key: pkcs12:file.p12 (password from "+passwordEnv+" or prompt) or remote:https://service (token from "+tokenEnv+")")
	tsa := fs.String("tsa", "", "address of the RFC 3161 time stamp service, required from B-T on")
	field := fs.String("field", "", "existing signature field (default: new invisible field)")
	reason := fs.String("reason", "", "reason of the signature")
	location := fs.String("location", "", "location of the signature")
	contact := fs.String("contact", "", "contact details of the signer")
	pos, err := parse(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || *signer == "" {
		fmt.Fprintf(stderr, "pdx sign: %v\n", msg.New("PDX-CLI-207", "expected exactly one PDF file and --signer"))
		return 2
	}
	in, err := os.ReadFile(pos[0])
	if err != nil {
		fmt.Fprintf(stderr, "pdx sign: %v\n", err)
		return 2
	}
	s, err := loadSigner(*signer, os.Stdin, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "pdx sign: %v\n", err)
		return 2
	}
	opt := sign.PDFOptions{Level: sign.Level(*level), Field: *field, Reason: *reason, Location: *location, ContactInfo: *contact}
	if *tsa != "" {
		opt.TSA = &sign.TSA{URL: *tsa}
	}
	signed, err := sign.SignPDF(context.Background(), in, s, opt)
	if err != nil {
		printErr(stderr, "sign", err)
		return 1
	}
	if *out == "" {
		*out = strings.TrimSuffix(pos[0], filepath.Ext(pos[0])) + "-signed.pdf"
	}
	if err := os.WriteFile(*out, signed, 0o644); err != nil {
		fmt.Fprintf(stderr, "pdx sign: %v\n", err)
		return 2
	}
	fmt.Fprintf(stdout, "%s: signed with PAdES %s\n", *out, opt.Level)
	return 0
}

// loadSigner reads a signer from the specification ART:ORT.
func loadSigner(spec string, stdin *os.File, stderr io.Writer) (sign.Signer, error) {
	kind, loc, ok := strings.Cut(spec, ":")
	if !ok || loc == "" {
		return nil, msg.Errorf("PDX-CLI-105", "signer %q does not have the form KIND:LOCATION, for example pkcs12:file.p12", spec)
	}
	switch kind {
	case "pkcs12":
		data, err := os.ReadFile(loc)
		if err != nil {
			return nil, err
		}
		pw, err := password(stdin, stderr)
		if err != nil {
			return nil, err
		}
		return sign.LoadPKCS12(data, pw)
	case "remote":
		return sign.NewRemoteSigner(context.Background(), loc, os.Getenv(tokenEnv), nil)
	}
	return nil, msg.Errorf("PDX-CLI-106", "unknown signer kind %q, allowed are pkcs12 and remote", kind)
}

// password reads the password from the environment or prompts for it on
// the terminal without echo.
func password(stdin *os.File, stderr io.Writer) (string, error) {
	if pw, ok := os.LookupEnv(passwordEnv); ok {
		return pw, nil
	}
	if fi, err := stdin.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return "", msg.Errorf("PDX-CLI-151", "no password: set %s or run in a terminal", passwordEnv)
	}
	echo := func(on bool) error {
		arg := "-echo"
		if on {
			arg = "echo"
		}
		cmd := exec.Command("stty", arg)
		cmd.Stdin = stdin
		return cmd.Run()
	}
	if err := echo(false); err != nil {
		return "", msg.Errorf("PDX-CLI-152", "prompt without echo not possible, set %s", passwordEnv)
	}
	defer func() {
		echo(true)
		fmt.Fprintln(stderr)
	}()
	fmt.Fprint(stderr, "Password of the key file: ")
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
