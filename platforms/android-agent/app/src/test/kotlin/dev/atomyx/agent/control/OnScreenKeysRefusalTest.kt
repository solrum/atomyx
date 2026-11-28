package dev.atomyx.agent.control

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Test

class OnScreenKeysRefusalTest {

    @Test
    fun noEditableFocusRefusesWithTheInputNotFocusedCode() {
        val result = onScreenKeysRefusal(editableFocused = false, total = 3)!!
        assertFalse(result.success)
        assertEquals(0, result.typed)
        assertEquals(3, result.total)
        assertEquals(CODE_INPUT_NOT_FOCUSED, result.code)
    }

    @Test
    fun editableFocusLetsTypingProceed() {
        assertNull(onScreenKeysRefusal(editableFocused = true, total = 3))
    }
}
