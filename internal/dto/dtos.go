package dto

type Result struct {
	Success  bool   `json:"success"`
	ErrorMsg string `json:"errorMsg,omitempty"`
	Data     any    `json:"data,omitempty"`
	Total    *int64 `json:"total,omitempty"`
}

func OK() Result {
	return Result{Success: true}
}

func OKWithData(data any) Result {
	return Result{Success: true, Data: data}
}

func OKWithList(data any, total int64) Result {
	return Result{Success: true, Data: data, Total: &total}
}

func Fail(message string) Result {
	return Result{Success: false, ErrorMsg: message}
}

type UserDTO struct {
	ID       int64  `json:"id"`
	NickName string `json:"nickName,omitempty"`
	Icon     string `json:"icon,omitempty"`
}

type LoginFormDTO struct {
	Phone    string `json:"phone"`
	Code     string `json:"code"`
	Password string `json:"password"`
}
