package dev.atomyx.agent.control

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class FocusedKeyPresserTest {

    @Test
    fun removesTheCharacterBeforeTheCursor() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("a1@", 3),
            FocusedKeyPresser.deleteOneCharacter("a1@ ", 4, 4),
        )
    }

    @Test
    fun removesTheCharacterBeforeACursorInTheMiddle() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("ac", 1),
            FocusedKeyPresser.deleteOneCharacter("abc", 2, 2),
        )
    }

    @Test
    fun removesTheSelectedRangeWhenOneExists() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("ad", 1),
            FocusedKeyPresser.deleteOneCharacter("abcd", 1, 3),
        )
    }

    @Test
    fun usesTheEndOfTheTextWhenTheFieldReportsNoCursor() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("ab", 2),
            FocusedKeyPresser.deleteOneCharacter("abc", -1, -1),
        )
    }

    @Test
    fun removesAWholeSurrogatePair() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("a", 1),
            FocusedKeyPresser.deleteOneCharacter("a😀", 3, 3),
        )
    }

    @Test
    fun removesNothingAtTheStartOfTheText() {
        assertNull(FocusedKeyPresser.deleteOneCharacter("abc", 0, 0))
    }

    @Test
    fun removesNothingFromEmptyText() {
        assertNull(FocusedKeyPresser.deleteOneCharacter("", -1, -1))
    }
}
