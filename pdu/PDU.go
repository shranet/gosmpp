package pdu

import (
	"encoding/hex"
	"fmt"
	"io"

	"github.com/linxGnu/gosmpp/data"
	"github.com/linxGnu/gosmpp/errors"
)

// PDU represents PDU interface.
type PDU interface {
	// Marshal PDU to buffer.
	Marshal(*ByteBuffer)

	// Unmarshal PDU from buffer.
	Unmarshal(*ByteBuffer) error

	// CanResponse indicates that PDU could response to SMSC.
	CanResponse() bool

	// GetResponse PDU.
	GetResponse() PDU

	// RegisterOptionalParam assigns an optional param.
	RegisterOptionalParam(Field)

	// GetHeader returns PDU header.
	GetHeader() Header

	// IsOk returns true if command status is OK.
	IsOk() bool

	// IsGNack returns true if PDU is GNack.
	IsGNack() bool

	// AssignSequenceNumber assigns sequence number auto-incrementally.
	AssignSequenceNumber()

	// ResetSequenceNumber resets sequence number.
	ResetSequenceNumber()

	// GetSequenceNumber returns assigned sequence number.
	GetSequenceNumber() int32

	// SetSequenceNumber manually sets sequence number.
	SetSequenceNumber(int32)
}

type base struct {
	Header
	ReadOptionalParameters bool
	OptionalParameters     map[Tag]Field
}

func newBase() (v base) {
	v.OptionalParameters = make(map[Tag]Field)
	v.ReadOptionalParameters = true
	v.AssignSequenceNumber()
	return
}

// GetHeader returns pdu header.
func (c *base) GetHeader() Header {
	return c.Header
}

func (c *base) unmarshal(b *ByteBuffer, bodyReader func(*ByteBuffer) error) (err error) {
	fullLen := b.Len()

	if err = c.Header.Unmarshal(b); err == nil {

		// try to unmarshal body
		if bodyReader != nil {
			err = bodyReader(b)
		}

		if err == nil && c.ReadOptionalParameters {
			// command length
			cmdLength := int(c.CommandLength)

			// got - total read byte(s)
			got := fullLen - b.Len()
			if got > cmdLength {
				err = errors.ErrInvalidPDU
				return
			}

			// body < command_length, still have optional parameters ?
			if got < cmdLength {
				var optParam []byte
				if optParam, err = b.ReadN(cmdLength - got); err == nil {
					err = c.unmarshalOptionalParam(optParam)
				}
				if err != nil {
					return
				}
			}

			// validate again
			if b.Len() != fullLen-cmdLength {
				err = errors.ErrInvalidPDU
			}
		}
	}

	return
}

func (c *base) unmarshalOptionalParam(optParam []byte) (err error) {
	buf := NewBuffer(optParam)
	for buf.Len() > 0 {
		var field Field
		if err = field.Unmarshal(buf); err == nil {
			c.OptionalParameters[field.Tag] = field
		} else {
			return
		}
	}
	return
}

// Marshal to buffer.
func (c *base) marshal(b *ByteBuffer, bodyWriter func(*ByteBuffer)) {
	bodyBuf := NewBuffer(nil)

	// body
	if bodyWriter != nil {
		bodyWriter(bodyBuf)
	}

	// optional body
	for _, v := range c.OptionalParameters {
		v.Marshal(bodyBuf)
	}

	// write header
	c.CommandLength = int32(data.PDU_HEADER_SIZE + bodyBuf.Len())
	c.Header.Marshal(b)

	// write body and its optional params
	b.WriteBuffer(bodyBuf)
}

// RegisterOptionalParam register optional param.
func (c *base) RegisterOptionalParam(tlv Field) {
	c.OptionalParameters[tlv.Tag] = tlv
}

// IsOk is status ok.
func (c *base) IsOk() bool {
	return c.CommandStatus == data.ESME_ROK
}

// IsGNack is generic n-ack.
func (c *base) IsGNack() bool {
	return c.CommandID == data.GENERIC_NACK
}

// Parse PDU from reader.
func Parse(r io.Reader) (pdu PDU, err error) {
	return ParseWithLogger(r, nil)
}

// ParseWithLogger PDU from reader and write to log
func ParseWithLogger(r io.Reader, logger data.SmsboxLogger) (pdu PDU, err error) {
	var headerBytes [16]byte

	if _, err = io.ReadFull(r, headerBytes[:]); err != nil {
		return
	}

	header := ParseHeader(headerBytes)

	logExtra := map[string]string{
		"api": "smpp",
	}

	commandIdName := "<nil>"
	if v, ok := data.CommandIDTypeName[header.CommandID]; ok {
		commandIdName = v
	}

	if logger != nil {
		logger.Info(fmt.Sprintf("SMPP recv: command id=%s, command status=%d, command length=%d, sequence number=%d, hex=%s", commandIdName, header.CommandStatus, header.CommandLength, header.SequenceNumber, hex.EncodeToString(headerBytes[:])), logExtra)
	}

	if header.CommandLength < 16 || header.CommandLength > data.MAX_PDU_LEN {
		err = errors.ErrInvalidPDU
		return
	}

	// read pdu body
	bodyBytes := make([]byte, header.CommandLength-16)
	if len(bodyBytes) > 0 {
		if _, err = io.ReadFull(r, bodyBytes); err != nil {
			return
		}
	}

	// try to create pdu
	if pdu, err = CreatePDUFromCmdID(header.CommandID); err == nil {
		buf := NewBuffer(make([]byte, 0, header.CommandLength))
		_, _ = buf.Write(headerBytes[:])
		if len(bodyBytes) > 0 {
			_, _ = buf.Write(bodyBytes)
		}
		err = pdu.Unmarshal(buf)
	}

	if logger != nil {
		// body_hex da SMS matni va raqamlar bor (slens da yashirin); tahlil
		// qilingan maydonlar va TLV - alohida (logFields).
		args := []interface{}{logExtra,
			"pdu_command_id", commandIdName,
			"pdu_command_status", fmt.Sprintf("%d", header.CommandStatus),
			"pdu_sequence_number", fmt.Sprintf("%d", header.SequenceNumber),
			"body_hex", hex.EncodeToString(bodyBytes),
		}
		if err != nil {
			args = append(args, "error", err.Error())
		} else {
			args = append(args, logFields(pdu)...)
		}
		logger.Info(fmt.Sprintf("SMPP body: command id=%s, sequence number=%d", commandIdName, header.SequenceNumber), args...)
	}

	return
}
