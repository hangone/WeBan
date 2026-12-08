package errs

// AccountBlocked 表示账号被限制或登录失效。当前账号停止，其他账号继续。
type AccountBlocked struct {
	Message string
}

func (e *AccountBlocked) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}
