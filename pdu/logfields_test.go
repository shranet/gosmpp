package pdu

import (
	"bytes"
	"testing"

	"github.com/linxGnu/gosmpp/data"

	"github.com/stretchr/testify/require"
)

// fieldLogger - "SMPP body" logining maydonlarini yig'adi.
type fieldLogger struct {
	fields map[string]string
}

func (l *fieldLogger) Info(message string, v ...interface{}) {
	if !bytes.HasPrefix([]byte(message), []byte("SMPP body")) {
		return
	}
	l.fields = map[string]string{}
	for i := 0; i < len(v); i++ {
		if m, ok := v[i].(map[string]string); ok {
			for k, val := range m {
				l.fields[k] = val
			}
			continue
		}
		l.fields[v[i].(string)] = v[i+1].(string)
		i++
	}
}

func (l *fieldLogger) Warn(string, ...interface{})                 {}
func (l *fieldLogger) Error(string, ...interface{})                {}
func (l *fieldLogger) Debug(string, ...interface{})                {}
func (l *fieldLogger) Printf(string, ...interface{})               {}
func (l *fieldLogger) LevelPrintLn(string, string, ...interface{}) {}

func parseLogged(t *testing.T, p PDU) map[string]string {
	t.Helper()
	buf := NewBuffer(nil)
	p.Marshal(buf)
	l := &fieldLogger{}
	_, err := ParseWithLogger(bytes.NewReader(buf.Bytes()), l)
	require.NoError(t, err)
	return l.fields
}

func TestLogFieldsSubmitSMResp(t *testing.T) {
	v := NewSubmitSMResp().(*SubmitSMResp)
	v.MessageID = "abc123"
	v.RegisterOptionalParam(Field{Tag: 0x1401, Data: []byte("TPL7\x00")})
	v.RegisterOptionalParam(Field{Tag: TagNetworkErrorCode, Data: []byte{0x03, 0x00, 0x01}})

	f := parseLogged(t, v)
	require.Equal(t, "abc123", f["pdu_message_id"])
	require.Equal(t, "0423=030001;1401=54504c3700(TPL7)", f["tlv"])
	require.Equal(t, "smpp", f["api"])
	require.NotEmpty(t, f["body_hex"])
	require.NotContains(t, f, "sms_text")
}

func TestLogFieldsDeliverSMReceipt(t *testing.T) {
	v := NewDeliverSM().(*DeliverSM)
	_ = v.SourceAddr.SetAddress("998901234567")
	_ = v.DestAddr.SetAddress("4546")
	v.EsmClass = data.SM_SMSC_DLV_RCPT_TYPE
	receipt := "id:42 sub:001 dlvrd:001 submit date:2612111914 done date:2612120900 stat:DELIVRD err:000 text:12345 - kod"
	require.NoError(t, v.Message.SetMessageWithEncoding(receipt, data.GSM7BIT))
	v.RegisterOptionalParam(Field{Tag: TagReceiptedMessageID, Data: []byte("42\x00")})
	v.RegisterOptionalParam(Field{Tag: TagMessagePayload, Data: []byte("maxfiy")})

	f := parseLogged(t, v)
	require.Equal(t, "998901234567", f["pdu_source_addr"])
	require.Equal(t, "4546", f["pdu_dest_addr"])
	require.Equal(t, "0x04", f["pdu_esm_class"])
	require.Equal(t, "id:42 sub:001 dlvrd:001 submit date:2612111914 done date:2612120900 stat:DELIVRD err:000", f["dlr_receipt"])
	// matn faqat sms_text da (message_payload ustun), TLV da - uzunligi
	require.Equal(t, "maxfiy", f["sms_text"])
	require.Equal(t, "001e=343200(42);0424=len:6", f["tlv"])
}

func TestLogFieldsDeliverSMMO(t *testing.T) {
	v := NewDeliverSM().(*DeliverSM)
	require.NoError(t, v.Message.SetMessageWithEncoding("salom text: bor", data.GSM7BIT))

	f := parseLogged(t, v)
	require.Equal(t, "salom text: bor", f["sms_text"])
	require.NotContains(t, f, "dlr_receipt")
	require.NotContains(t, f, "tlv")
}
