package cmd

import (
	"errors"
	"path/filepath"

	"github.com/cys001x/cf-tool-x/client"
	"github.com/cys001x/cf-tool-x/config"
)

// prepareTemplate validates the template configuration and reads the default
// template source when template generation is enabled.
func prepareTemplate(cfg *config.Config, cln *client.Client) (source, ext string, err error) {
	if !cfg.GenAfterParse {
		return "", "", nil
	}
	if len(cfg.Template) == 0 {
		return "", "", errors.New("You have to add at least one code template by `cf config`")
	}
	path := cfg.Template[cfg.Default].Path
	ext = filepath.Ext(path)
	source, err = readTemplateSource(path, cln)
	return
}

// genTemplates generates one code file for every problem whose samples were
// fully saved. Nothing is generated when the option is off.
func genTemplates(cfg *config.Config, source, ext string, problems, paths []string, info client.Info) {
	if !cfg.GenAfterParse {
		return
	}
	for i, path := range paths {
		gen(source, path, ext, info.FilePrefix(problems[i]))
	}
}

// downloadAndGen downloads the requested artifacts and generates templates for
// the problems whose samples were fully saved. Templates are generated after
// the final download attempt only, so a login retry never generates twice.
func downloadAndGen(cfg *config.Config, cln *client.Client, info client.Info, withStatement bool) (err error) {
	source, ext, err := prepareTemplate(cfg, cln)
	if err != nil {
		return err
	}
	problems, paths, err := downloadWithRetry(cln.Login, func() ([]string, []string, error) {
		if withStatement {
			return cln.ParseWithStatement(info)
		}
		return cln.Parse(info)
	})
	genTemplates(cfg, source, ext, problems, paths, info)
	return err
}

// Parse command
func Parse() (err error) {
	return downloadAndGen(config.Instance, client.Instance, Args.Info, false)
}
