package webfacade

import (
	"github.com/coffeehc/base/errors"
	"github.com/coffeehc/commons/coder"
	"github.com/gofiber/fiber/v3"
	"google.golang.org/protobuf/proto"
)

// SendPBSuccess 序列化消息并通过 Protobuf 响应外壳发送。
func SendPBSuccess(c fiber.Ctx, data proto.Message, code int64) error {
	resp := &PBResponse{
		Success: true,
		Code:    code,
	}
	payload, e := coder.PBCoder.Marshal(data)
	if e != nil {
		resp.Success = false
		resp.Message = "返回数据序列化失败"
	} else {
		resp.Payload = payload
	}
	body, err := coder.PBCoder.Marshal(resp)
	if err != nil {
		return c.SendStatus(500)
	}
	c.Set(fiber.HeaderContentType, PBContentType)
	return c.Send(body)
}

// SendPBErrors 使用与 SendErrors 相同的安全错误分类。
func SendPBErrors(c fiber.Ctx, err error, code int64, statusCode int) error {
	return SendPBError(c, publicErrorMessage(err), code, statusCode)
}

// SendPBError 按指定状态返回可公开的错误。
func SendPBError(c fiber.Ctx, message string, code int64, statusCode int) error {
	resp := &PBResponse{
		Success: false,
		Code:    code,
		Message: message,
	}
	body, err := coder.PBCoder.Marshal(resp)
	if err != nil {
		return c.SendStatus(500)
	}
	c.Set(fiber.HeaderContentType, PBContentType)
	return c.Status(statusCode).Send(body)
}

// ReadPBResponse 只返回解码错误，调用方控制响应长度，禁止记录原始载荷。
func ReadPBResponse(body []byte, payload proto.Message) error {
	response := &PBResponse{}
	if err := coder.PBCoder.Unmarshal(body, response); err != nil {
		return errors.ConverError(err)
	}
	if !response.Success {
		return errors.BuildError(response.GetCode(), response.GetMessage())
	}
	return coder.PBCoder.Unmarshal(response.GetPayload(), payload)
}
