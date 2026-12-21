package pl.synlibris.app.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** One loan (LEND-070). */
@Serializable
data class Loan(
    val id: String,
    val direction: String = "out",
    @SerialName("item_id") val itemId: String = "",
    @SerialName("copy_id") val copyId: String = "",
    val title: String = "",
    @SerialName("has_cover") val hasCover: Boolean = false,
    @SerialName("friend_id") val friendId: String = "",
    @SerialName("friend_name") val friendName: String = "",
    @SerialName("started_on") val startedOn: String = "",
    @SerialName("due_on") val dueOn: String = "",
    @SerialName("days_left") val daysLeft: Int? = null,
    val state: String = "open",
    val reminders: Boolean = true,
    @SerialName("due_soon_days") val dueSoonDays: Int = 3,
    val note: String = "",
    @SerialName("last_reminded_at") val lastRemindedAt: String = "",
    @SerialName("created_by") val createdBy: String = "",
    @SerialName("created_by_me") val createdByMe: Boolean = false,
    @SerialName("returned_at") val returnedAt: String = "",
    @SerialName("returned_by") val returnedBy: String = "",
    @SerialName("closed_reason") val closedReason: String = "",
)

@Serializable
data class LoanList(val loans: List<Loan> = emptyList())

@Serializable
data class Due(
    @SerialName("due_soon") val dueSoon: List<LoanNotice> = emptyList(),
    val overdue: List<LoanNotice> = emptyList(),
    @SerialName("overdue_count") val overdueCount: Int = 0,
)

/** A due-soon or overdue line, worded by the NAS (LEND-080). */
@Serializable
data class LoanNotice(val id: String = "", @SerialName("item_id") val itemId: String = "", val text: String = "")

@Serializable
data class LoanDefaults(@SerialName("default_period") val period: String = "1m", @SerialName("due_soon_days") val dueSoonDays: Int = 3)

/** A friend from the family's list (LEND-010); contact details are shown, never stored on the phone. */
@Serializable
data class Friend(
    val id: String,
    val name: String = "",
    val phone: String = "",
    val email: String = "",
    val note: String = "",
    val channel: String = "",
    val deleted: Boolean = false,
    @SerialName("has_from_us") val hasFromUs: Int = 0,
    @SerialName("we_have") val weHave: Int = 0,
)

@Serializable
data class FriendList(val friends: List<Friend> = emptyList())

@Serializable
data class FriendPage(
    val friend: Friend,
    @SerialName("has_from_us") val hasFromUs: List<Loan> = emptyList(),
    @SerialName("we_have") val weHave: List<Loan> = emptyList(),
    val history: List<Loan> = emptyList(),
)

@Serializable
data class FriendIn(val name: String? = null, val phone: String? = null, val email: String? = null, val note: String? = null, val channel: String? = null)

@Serializable
data class NewLoan(
    val direction: String,
    @SerialName("item_id") val itemId: String? = null,
    @SerialName("copy_id") val copyId: String? = null,
    @SerialName("friend_id") val friendId: String? = null,
    val friend: FriendIn? = null,
    val due: String = "",
    val note: String = "",
)

/** A prepared text (LEND-090): the user copies it and sends it themselves. */
@Serializable
data class LoanText(val text: String = "", val friend: String = "", val phone: String = "", val email: String = "")

@Serializable
data class CopyIn(val status: String)
