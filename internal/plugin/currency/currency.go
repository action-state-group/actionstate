// Package currency holds the ISO 4217 minor units both launchers and the
// deal profile read amounts with, so neither module needs the other for them.
package currency

import "strings"

// MinorUnits is a currency's ISO 4217 minor units: the assetScale of an
// amount in minor units. ok is false for a code with none (a metal, a
// fund code without them) or an unknown one.
func MinorUnits(currency string) (scale int, ok bool) {
	if scale, ok := minorUnitExceptions[currency]; ok {
		return scale, true
	}
	if strings.Contains(twoDecimalCurrencies, " "+currency+" ") && len(currency) == 3 {
		return 2, true
	}
	return 0, false
}

// ISO 4217 codes with minor units other than two.
var minorUnitExceptions = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0, "PYG": 0,
	"RWF": 0, "UGX": 0, "UYI": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
	"CLF": 4, "UYW": 4,
}

// ISO 4217 codes with two minor units, including ANG and BGN, withdrawn
// for XCG and EUR but still on older deals.
const twoDecimalCurrencies = " AED AFN ALL AMD ANG AOA ARS AUD AWG AZN BAM BBD BDT BGN BMD BND BOB BOV BRL BSD BTN BWP BYN BZD" +
	" CAD CDF CHE CHF CHW CNY COP COU CRC CUP CVE CZK DKK DOP DZD EGP ERN ETB EUR FJD FKP GBP GEL GHS GIP GMD GTQ GYD" +
	" HKD HNL HTG HUF IDR ILS INR IRR JMD KES KGS KHR KPW KYD KZT LAK LBP LKR LRD LSL MAD MDL MGA MKD MMK MNT MOP MRU" +
	" MUR MVR MWK MXN MXV MYR MZN NAD NGN NIO NOK NPR NZD PAB PEN PGK PHP PKR PLN QAR RON RSD RUB SAR SBD SCR SDG SEK" +
	" SGD SHP SLE SOS SRD SSP STN SVC SYP SZL THB TJS TMT TOP TRY TTD TWD TZS UAH USD USN UYU UZS VED VES WST XCD XCG" +
	" YER ZAR ZMW ZWG "
