package client

// Statement fetches the statements of the problems described by info.
func (c *Client) Statement(info Info) error {
	_, err := c.download(info, downloadStatement)
	return err
}
