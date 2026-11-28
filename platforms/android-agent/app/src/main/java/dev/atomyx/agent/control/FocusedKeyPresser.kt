package dev.atomyx.agent.control

import android.accessibilityservice.AccessibilityService
import android.os.Build
import android.os.Bundle
import android.view.accessibility.AccessibilityNodeInfo

/**
 * Presses keys that act on the focused editable field: the field's IME
 * action for `enter` and a one-character removal for `delete`.
 *
 * Every call resolves the focused node fresh and recycles it before
 * returning, because a node held across calls goes stale as soon as the
 * keyboard appears or the view tree changes.
 */
class FocusedKeyPresser(
    private val service: AccessibilityService,
) {

    /** Outcome of a focused-field key press. */
    sealed class Outcome {
        object Performed : Outcome()

        /** No editable node has input focus, so nothing could be acted on. */
        object NoFocus : Outcome()

        /** The field is focused but the platform did not perform the key. */
        data class NotPerformed(val reason: String) : Outcome()
    }

    fun press(key: String, count: Int = 1): Outcome {
        val root = service.rootInActiveWindow ?: return Outcome.NoFocus
        val focused = root.findFocus(AccessibilityNodeInfo.FOCUS_INPUT) ?: return Outcome.NoFocus
        try {
            if (!focused.isEditable) return Outcome.NoFocus
            return when (key) {
                KEY_ENTER -> pressEnter(focused)
                KEY_DELETE -> pressDelete(focused, count)
                else -> Outcome.NotPerformed("Unsupported focused-field key.")
            }
        } finally {
            try { focused.recycle() } catch (_: Exception) {}
        }
    }

    private fun pressEnter(focused: AccessibilityNodeInfo): Outcome {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return Outcome.NotPerformed(NO_IME_ACTION_REASON)
        val action = AccessibilityNodeInfo.AccessibilityAction.ACTION_IME_ENTER
        if (!focused.actionList.contains(action)) return Outcome.NotPerformed(NO_IME_ACTION_REASON)
        return if (focused.performAction(action.id)) Outcome.Performed
        else Outcome.NotPerformed(NO_IME_ACTION_REASON)
    }

    private fun pressDelete(focused: AccessibilityNodeInfo, count: Int): Outcome {
        val text = if (focused.isShowingHintText) "" else focused.text?.toString() ?: ""
        val edit = deleteCharacters(text, focused.textSelectionStart, focused.textSelectionEnd, count)
            ?: return Outcome.Performed
        val args = Bundle().apply {
            putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, edit.text)
        }
        if (!focused.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, args)) {
            return Outcome.NotPerformed("The focused field rejected the edit.")
        }
        val selection = Bundle().apply {
            putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_START_INT, edit.cursor)
            putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_END_INT, edit.cursor)
        }
        focused.performAction(AccessibilityNodeInfo.ACTION_SET_SELECTION, selection)
        return Outcome.Performed
    }

    /** The text left after a deletion and where the cursor belongs in it. */
    data class DeleteEdit(val text: String, val cursor: Int)

    companion object {
        const val KEY_ENTER = "enter"
        const val KEY_DELETE = "delete"

        /** The keys this presser handles. */
        val KEYS: Set<String> = setOf(KEY_ENTER, KEY_DELETE)

        private const val NO_IME_ACTION_REASON = "The focused field has no editor action to perform."

        /**
         * Removes the selected range, or up to [count] characters before
         * the cursor when nothing is selected, and returns null when there
         * is nothing to remove. A negative selection means the field reports
         * no cursor, so the end of the text is used. A surrogate pair
         * counts as one character.
         */
        fun deleteCharacters(text: String, selectionStart: Int, selectionEnd: Int, count: Int = 1): DeleteEdit? {
            val end = if (selectionEnd < 0) text.length else selectionEnd.coerceAtMost(text.length)
            val start = if (selectionStart < 0) end else selectionStart.coerceAtMost(end)
            if (start != end) {
                return DeleteEdit(text.removeRange(start, end), start)
            }
            var cursor = start
            repeat(count) {
                if (cursor == 0) return@repeat
                val width = if (cursor >= 2 && Character.isLowSurrogate(text[cursor - 1]) &&
                    Character.isHighSurrogate(text[cursor - 2])
                ) 2 else 1
                cursor -= width
            }
            if (cursor == start) return null
            return DeleteEdit(text.removeRange(cursor, start), cursor)
        }
    }
}
