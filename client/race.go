package client

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/cys001x/cf-tool-x/util"

	"github.com/fatih/color"
)

func findCountdown(body []byte) (int, error) {
	reg := regexp.MustCompile(`class=["']countdown["'][\s\S]*?(\d+):(\d+):(\d+)`)
	tmp := reg.FindSubmatch(body)
	if tmp == nil {
		return 0, errors.New("Cannot find any countdown")
	}
	h, _ := strconv.Atoi(string(tmp[1]))
	m, _ := strconv.Atoi(string(tmp[2]))
	s, _ := strconv.Atoi(string(tmp[3]))
	return h*60*60 + m*60 + s, nil
}

func waitForRaceCountdown(out io.Writer, count int, interactive, shellUpdates bool, sleep func(time.Duration)) {
	hourWidth := max(2, len(strconv.Itoa(count/3600)))
	for {
		fmt.Fprintf(out, "Countdown: %0*d:%02d:%02d", hourWidth, count/3600, count/60%60, count%60)
		if !interactive || count == 0 {
			fmt.Fprintln(out)
		}
		if count == 0 || (!interactive && !shellUpdates) {
			sleep(time.Duration(count) * time.Second)
			return
		}
		sleep(time.Second)
		count--
		if interactive {
			fmt.Fprint(out, "\r")
		}
	}
}

// RaceContest wait for contest starting
func (c *Client) RaceContest(info Info) (err error) {
	color.Cyan("Race " + info.Hint())

	URL, err := info.ProblemSetURL(c.host)
	if err != nil {
		return
	}
	if info.ProblemType == "acmsguru" {
		return errors.New(ErrorNotSupportAcmsguru)
	}

	URL = URL + "/countdown"

	body, err := util.GetBody(c.client, URL)
	if err != nil {
		return
	}

	_, err = findHandle(body)
	if err != nil {
		return
	}

	if !bytes.Contains(body, []byte(`Go!</a>`)) {
		count, err := findCountdown(body)
		if err != nil {
			return err
		}
		waitForRaceCountdown(os.Stdout, count, stdoutIsTerminal(), os.Getenv("CF_REPL_RACE_COUNTDOWN") == "1", time.Sleep)
		time.Sleep(900 * time.Millisecond)
	}

	return
}
