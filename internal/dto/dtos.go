package dto

type Result struct {
	Success  bool   `json:"success"`
	ErrorMsg string `json:"errorMsg,omitempty"`
	Data     any    `json:"data,omitempty"`
}

func OK() Result {
	return Result{Success: true}
}

func OKWithData(data any) Result {
	return Result{Success: true, Data: data}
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
	Phone string `json:"phone"`
	Code  string `json:"code"`
}

// ScrollResult 滚动分页查询结果（关注推送收件箱）
type ScrollResult struct {
	List    any   `json:"list"`
	MinTime int64 `json:"minTime"`
}
