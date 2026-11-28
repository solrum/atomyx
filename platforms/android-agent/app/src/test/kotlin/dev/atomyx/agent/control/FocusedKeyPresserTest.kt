package dev.atomyx.agent.control

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class FocusedKeyPresserTest {

    @Test
    fun removesTheCharacterBeforeTheCursor() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("a1@", 3),
            FocusedKeyPresser.deleteCharacters("a1@ ", 4, 4),
        )
    }

    @Test
    fun removesTheCharacterBeforeACursorInTheMiddle() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("ac", 1),
            FocusedKeyPresser.deleteCharacters("abc", 2, 2),
        )
    }

    @Test
    fun removesTheSelectedRangeWhenOneExists() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("ad", 1),
            FocusedKeyPresser.deleteCharacters("abcd", 1, 3),
        )
    }

    @Test
    fun usesTheEndOfTheTextWhenTheFieldReportsNoCursor() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("ab", 2),
            FocusedKeyPresser.deleteCharacters("abc", -1, -1),
        )
    }

    @Test
    fun removesAWholeSurrogatePair() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("a", 1),
            FocusedKeyPresser.deleteCharacters("a😀", 3, 3),
        )
    }

    @Test
    fun removesSeveralCharactersBeforeTheCursor() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("abc", 3),
            FocusedKeyPresser.deleteCharacters("abcdef", 6, 6, 3),
        )
    }

    @Test
    fun stopsAtTheStartWhenTheCountExceedsTheText() {
        assertEquals(
            FocusedKeyPresser.DeleteEdit("c", 0),
            FocusedKeyPresser.deleteCharacters("abc", 2, 2, 5),
        )
    }

    @Test
    fun removesNothingAtTheStartOfTheText() {
        assertNull(FocusedKeyPresser.deleteCharacters("abc", 0, 0))
    }

    @Test
    fun removesNothingFromEmptyText() {
        assertNull(FocusedKeyPresser.deleteCharacters("", -1, -1))
    }
}
