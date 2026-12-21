package pl.synlibris.app.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import pl.synlibris.app.data.LookupResult

/** APP-070: after Android stops the app in the background, the user comes back where they were. */
class SavedScreensTest {
    @Test fun openScreensComeBack() {
        val stack = listOf(Screen.Start, Screen.Library, Screen.Item("i1"), Screen.Friend("f1"))
        assertEquals(listOf(Screen.Library, Screen.Item("i1"), Screen.Friend("f1")), loadScreens(saveScreens(stack)))
    }

    @Test fun passingAnswersAreNotKept() {
        val stack = listOf(Screen.Library, Screen.Scan, Screen.Result(LookupResult()), Screen.Item("i1"))
        assertEquals(listOf(Screen.Library, Screen.Scan), loadScreens(saveScreens(stack)))
    }

    @Test fun nothingOrGarbageMeansTheLibrary() {
        assertNull(loadScreens(null))
        assertNull(loadScreens("not json"))
        assertNull(loadScreens(saveScreens(listOf(Screen.Start, Screen.Pairing))))
    }
}
