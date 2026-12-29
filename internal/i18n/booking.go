package i18n

// BookingLocale also supports Chinese transactional mail and calendar events.
// The calendar UI's language picker stays limited to the full catalogues.
func BookingLocale(code string) *Locale {
	if code == "zh" {
		return bookingZH
	}
	return Get(code)
}

var bookingZH = &Locale{Code: "zh", strings: map[string]string{
	"date_format": "%[4]d年%[3]s%[2]d日 %[1]s", "clock_format": "24h",
	"dow_short_sun": "周日", "dow_short_mon": "周一", "dow_short_tue": "周二", "dow_short_wed": "周三", "dow_short_thu": "周四", "dow_short_fri": "周五", "dow_short_sat": "周六",
	"month_short_jan": "1月", "month_short_feb": "2月", "month_short_mar": "3月", "month_short_apr": "4月", "month_short_may": "5月", "month_short_jun": "6月", "month_short_jul": "7月", "month_short_aug": "8月", "month_short_sep": "9月", "month_short_oct": "10月", "month_short_nov": "11月", "month_short_dec": "12月",
	"email_greeting": "%s，你好！", "email_confirmed_lead": "你的预约已确认。", "email_cancelled_lead": "你的预约已取消。", "email_rescheduled_lead": "你的预约时间已更改。", "email_reminder_lead": "你预约的会议即将开始。",
	"email_label_event": "会议", "email_label_with": "参会人", "email_label_start": "开始时间", "email_label_end": "结束时间", "email_label_when": "时间", "email_label_location": "地点", "email_label_reason": "原因", "email_label_was": "原时间", "email_label_now": "新时间",
	"email_add_to_calendar": "添加到日历", "email_add_to_calendar_updated": "将新时间添加到日历", "email_calendar_google": "Google 日历", "email_calendar_outlook": "Outlook 日历",
	"email_booking_reference": "预约编号 %s", "email_manage_link_intro": "改期或取消预约", "email_manage_link_intro_reschedule": "再次改期或取消预约", "email_rebook_intro": "重新预约", "email_manage_button": "改期或取消预约", "email_rebook_button": "重新预约",
	"email_subject_confirmed": "预约已确认 · %s", "email_subject_cancelled": "预约已取消 · %s", "email_subject_rescheduled": "预约已改期 · %s", "email_subject_reminder": "会议提醒 · %s",
	"email_booking_with": "与 %s 的会议", "calendar_event_summary": "%s · %s", "calendar_event_booking_id": "预约编号 %s",
}}
