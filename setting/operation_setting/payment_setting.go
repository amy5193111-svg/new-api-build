package operation_setting

import (
	"github.com/QuantumNous/new-api/setting/config"
	"math"
	"strconv"
	"strings"
)

type PaymentSetting struct {
	AmountOptions  []float64          `json:"amount_options"`
	AmountDiscount map[string]float64 `json:"amount_discount"` // 充值金额对应的折扣，例如 100 元 0.9 表示 100 元充值享受 9 折优惠

	// 自定义补丁：充值折扣黑白名单（可在后台 options 增删，允许为空）
	// 黑名单：这些用户「邀请来的用户」充值不给任何优惠（按原价）。填「邀请人」的用户 ID。
	DiscountBlacklistInviterIds []int `json:"discount_blacklist_inviter_ids"`
	// 白名单：这些用户组的用户，30 元及以上档位固定 9 折。
	DiscountWhitelistGroups []string `json:"discount_whitelist_groups"`

	ComplianceConfirmed    bool   `json:"compliance_confirmed"`
	ComplianceTermsVersion string `json:"compliance_terms_version"`
	ComplianceConfirmedAt  int64  `json:"compliance_confirmed_at"`
	ComplianceConfirmedBy  int    `json:"compliance_confirmed_by"`
	ComplianceConfirmedIP  string `json:"compliance_confirmed_ip"`
}

const CurrentComplianceTermsVersion = "v1"

// 默认配置
var paymentSetting = PaymentSetting{
	AmountOptions:  []float64{10, 20, 50, 100, 200, 500},
	AmountDiscount: map[string]float64{},
}

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("payment_setting", &paymentSetting)
}

func GetPaymentSetting() *PaymentSetting {
	return &paymentSetting
}

func GetAmountDiscount(amount float64) float64 {
	const tolerance = 0.01
	bestDistance := tolerance + 1
	bestDiscount := 1.0
	for rawAmount, discount := range paymentSetting.AmountDiscount {
		presetAmount, err := strconv.ParseFloat(rawAmount, 64)
		if err != nil || discount <= 0 {
			continue
		}
		distance := math.Abs(amount - presetAmount)
		if distance <= tolerance && distance < bestDistance {
			bestDistance = distance
			bestDiscount = discount
		}
	}
	return bestDiscount
}

// ===== 充值折扣黑白名单覆盖（自定义补丁）=====
// 语义：
//  1) 黑名单（邀请人 ID）：该被邀请用户的充值折扣恒为 1.0（原价，不享任何优惠）。
//     优先级最高，覆盖一切。
//  2) 白名单（用户组）：仅对“30 元及以上”的档位强制 10% 折扣（0.9）。
//     优先级次高，只在不命中黑名单时生效。
//  3) 其余情况：沿用主站 AmountDiscount 配置。
// 两个名单均可为空、均可通过后台 options 增删，无需重启（配置会从 DB 自动重载）。

// WhitelistDiscountRate 白名单用户享有的折扣（固定 10% off）
const WhitelistDiscountRate = 0.9

// WhitelistMinAmount 白名单折扣生效的最低档位金额
const WhitelistMinAmount = 30.0

func inIntSlice(v int, list []int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func inStrSlice(v string, list []string) bool {
	v = strings.TrimSpace(v)
	for _, x := range list {
		if strings.EqualFold(strings.TrimSpace(x), v) {
			return true
		}
	}
	return false
}

// userGroupContains 判断用户所属分组是否命中白名单。
// users.group 可能是单值，也可能是逗号分隔的多组，逐段比对。
func userGroupContains(group string, whitelist []string) bool {
	if len(whitelist) == 0 || strings.TrimSpace(group) == "" {
		return false
	}
	for _, g := range strings.Split(group, ",") {
		if inStrSlice(g, whitelist) {
			return true
		}
	}
	return false
}

// ResolveAmountDiscount 按用户维度解析某个充值档位的实际折扣。
// inviterId: 当前用户的邀请人 ID（0 表示无邀请人）
// group:     当前用户所属分组
// 返回值 1.0 表示原价无优惠。
func ResolveAmountDiscount(amount float64, inviterId int, group string) float64 {
	// ① 最高优先：邀请人在黑名单 → 恒原价，不享受任何优惠
	if inviterId > 0 && inIntSlice(inviterId, paymentSetting.DiscountBlacklistInviterIds) {
		return 1.0
	}
	// ② 次高：用户组在白名单，且档位金额 ≥ 30 → 固定 10% 折扣
	if amount >= WhitelistMinAmount && userGroupContains(group, paymentSetting.DiscountWhitelistGroups) {
		if base := GetAmountDiscount(amount); base > WhitelistDiscountRate {
			return WhitelistDiscountRate
		}
	}
	// ③ 默认：主站公告折扣
	return GetAmountDiscount(amount)
}

// ResolveAmountDiscountMap 生成“按用户覆盖后”的档位折扣表，供前端展示。
// 保证展示与实际支付使用完全相同的判定逻辑。
func ResolveAmountDiscountMap(inviterId int, group string) map[string]float64 {
	out := make(map[string]float64, len(paymentSetting.AmountOptions))
	for _, amt := range paymentSetting.AmountOptions {
		key := strconv.FormatFloat(amt, 'f', -1, 64)
		out[key] = ResolveAmountDiscount(amt, inviterId, group)
	}
	return out
}

func IsPaymentComplianceConfirmed() bool {
	return paymentSetting.ComplianceConfirmed &&
		paymentSetting.ComplianceTermsVersion == CurrentComplianceTermsVersion
}
