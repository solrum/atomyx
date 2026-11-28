package dev.atomyx.agent.control

import dev.atomyx.agent.control.router.focusedKeyReply
import dev.atomyx.agent.control.router.typeKeyboardReply
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class FocusedKeyReplyTest {

    @Test
    fun performedReplyIsOkWithNoCode() {
        assertEquals(mapOf<String, Any>("ok" to true), focusedKeyReply(FocusedKeyPresser.Outcome.Performed))
    }

    @Test
    fun noFocusReplyCarriesTheInputNotFocusedCode() {
        val reply = focusedKeyReply(FocusedKeyPresser.Outcome.NoFocus)
        assertEquals(false, reply["ok"])
        assertEquals("INPUT_NOT_FOCUSED", reply["code"])
    }

    @Test
    fun notPerformedReplyCarriesTheReasonAndNoCode() {
        val reply = focusedKeyReply(FocusedKeyPresser.Outcome.NotPerformed("because"))
        assertEquals(false, reply["ok"])
        assertEquals("because", reply["reason"])
        assertFalse(reply.containsKey("code"))
    }

    @Test
    fun typeReplyOmitsTheCodeWhenTheResultHasNone() {
        val reply = typeKeyboardReply(TypeResult(false, 0, 1, "nope"))
        assertFalse(reply.containsKey("code"))
    }

    @Test
    fun typeReplyCarriesTheCodeWhenTheResultHasOne() {
        val reply = typeKeyboardReply(TypeResult(false, 0, 1, "nope", CODE_INPUT_NOT_FOCUSED))
        assertEquals("INPUT_NOT_FOCUSED", reply["code"])
    }

    @Test
    fun deleteIsRefusedInAPasswordField() {
        assertTrue(FocusedKeyPresser.deleteRefusal(true, "•••") != null)
    }

    @Test
    fun deleteIsRefusedWhenTheFieldExposesNoText() {
        assertTrue(FocusedKeyPresser.deleteRefusal(false, null) != null)
    }

    @Test
    fun deleteIsAllowedInAReadableField() {
        assertNull(FocusedKeyPresser.deleteRefusal(false, "abc"))
        assertNull(FocusedKeyPresser.deleteRefusal(false, ""))
    }

    @Test
    fun enterIsRefusedBelowApi30EvenWithTheAction() {
        assertTrue(FocusedKeyPresser.enterRefusal(29, true) != null)
    }

    @Test
    fun enterIsRefusedWithoutTheAction() {
        assertTrue(FocusedKeyPresser.enterRefusal(33, false) != null)
    }

    @Test
    fun enterIsAllowedFromApi30WithTheAction() {
        assertNull(FocusedKeyPresser.enterRefusal(30, true))
    }
}
