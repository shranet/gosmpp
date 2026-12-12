package pdu

import (
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/linxGnu/gosmpp/data"
)

// logFields - kelgan PDU ning log maydonlari (kalit, qiymat juftlari).
// Graylog da qidirish va operatorlar qo'shayotgan qo'shimcha ma'lumotni
// (TLV) ko'rish uchun. SMS matni faqat sms_text da (slens da yashirin).
func logFields(p PDU) []interface{} {
	var kv []interface{}
	switch v := p.(type) {
	case *SubmitSMResp:
		kv = append(kv, "pdu_message_id", v.MessageID)
	case *DataSMResp:
		kv = append(kv, "pdu_message_id", v.MessageID)
	case *QuerySMResp:
		kv = append(kv, "pdu_message_id", v.MessageID)
	case *DeliverSM:
		kv = append(kv,
			"pdu_source_addr", v.SourceAddr.Address(),
			"pdu_dest_addr", v.DestAddr.Address(),
			"pdu_esm_class", fmt.Sprintf("0x%02x", v.EsmClass),
			"pdu_registered_delivery", fmt.Sprintf("0x%02x", v.RegisteredDelivery),
		)
		if enc := v.Message.Encoding(); enc != nil {
			kv = append(kv, "pdu_data_coding", fmt.Sprintf("0x%02x", enc.DataCoding()))
		}
		if msg, err := v.Message.GetMessage(); err == nil && msg != "" {
			kv = append(kv, "sms_text", msg)
			if v.EsmClass&0x3C == data.SM_SMSC_DLV_RCPT_TYPE {
				kv = append(kv, "dlr_receipt", receiptWithoutText(msg))
			}
		}
	case *DataSM:
		kv = append(kv,
			"pdu_source_addr", v.SourceAddr.Address(),
			"pdu_dest_addr", v.DestAddr.Address(),
			"pdu_esm_class", fmt.Sprintf("0x%02x", v.EsmClass),
			"pdu_registered_delivery", fmt.Sprintf("0x%02x", v.RegisteredDelivery),
			"pdu_data_coding", fmt.Sprintf("0x%02x", v.DataCoding),
		)
	}
	if b := optionalParams(p); b != nil {
		if tlv := formatTLV(b.OptionalParameters); tlv != "" {
			kv = append(kv, "tlv", tlv)
		}
		if f, ok := b.OptionalParameters[TagMessagePayload]; ok {
			kv = append(kv, "sms_text", f.String())
		}
	}
	return kv
}

func optionalParams(p PDU) *base {
	switch v := p.(type) {
	case *SubmitSMResp:
		return &v.base
	case *DataSMResp:
		return &v.base
	case *QuerySMResp:
		return &v.base
	case *DeliverSM:
		return &v.base
	case *DataSM:
		return &v.base
	}
	return nil
}

// formatTLV - "001e=3132(12);0427=02" (teg tartibida). Qiymat hex da, bosma
// ASCII bo'lsa qavsda matni ham. message_payload (SMS matni) - faqat
// uzunligi: matni sms_text da.
func formatTLV(params map[Tag]Field) string {
	if len(params) == 0 {
		return ""
	}
	tags := make([]Tag, 0, len(params))
	for t := range params {
		tags = append(tags, t)
	}
	sort.Slice(tags, func(i, j int) bool { return tags[i] < tags[j] })

	var sb strings.Builder
	for i, t := range tags {
		if i > 0 {
			sb.WriteByte(';')
		}
		d := params[t].Data
		sb.WriteString(t.Hex())
		if t == TagMessagePayload {
			fmt.Fprintf(&sb, "=len:%d", len(d))
			continue
		}
		sb.WriteByte('=')
		sb.WriteString(hex.EncodeToString(d))
		if s, ok := printable(d); ok {
			fmt.Fprintf(&sb, "(%s)", s)
		}
	}
	return sb.String()
}

// printable - oxirgi 0x00 siz, hammasi bosma ASCII bo'lsa matn.
func printable(d []byte) (string, bool) {
	if n := len(d); n > 0 && d[n-1] == 0 {
		d = d[:n-1]
	}
	if len(d) == 0 {
		return "", false
	}
	for _, c := range d {
		if c < 0x20 || c > 0x7e {
			return "", false
		}
	}
	return string(d), true
}

// receiptWithoutText - DLR (id:.. stat:.. err:.. text:..) dan text: qismi
// (SMS ning boshi) olib tashlanadi.
func receiptWithoutText(msg string) string {
	if i := strings.Index(strings.ToLower(msg), "text:"); i >= 0 {
		return strings.TrimSpace(msg[:i])
	}
	return msg
}
