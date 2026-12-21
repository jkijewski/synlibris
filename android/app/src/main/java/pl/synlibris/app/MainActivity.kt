package pl.synlibris.app

import android.app.Application
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.launch
import pl.synlibris.app.ui.AppModel
import pl.synlibris.app.ui.Root
import pl.synlibris.app.ui.SynTheme

/**
 * Keeps the in-memory state across rotation. When Android stops the app in
 * the background, only the list of open screens is saved (in the system's
 * saved state, never on disk by the app), so the user comes back where they
 * were.
 */
class ModelHolder(app: Application, handle: SavedStateHandle) : AndroidViewModel(app) {
    val model = AppModel(app).apply { restore(handle.get<Bundle>(STATE)?.getString(STACK)) }

    init {
        handle.setSavedStateProvider(STATE) { Bundle().apply { putString(STACK, model.savedStack()) } }
    }

    private companion object {
        const val STATE = "synlibris"
        const val STACK = "stack"
    }
}

class MainActivity : ComponentActivity() {
    private val holder: ModelHolder by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val m = holder.model
        setContent {
            SynTheme {
                BackHandler(enabled = m.stack.size > 1) { m.back() }
                Root(m)
            }
        }
    }

    /** Back in the foreground, maybe on another network: local address first (APP-015). */
    override fun onResume() {
        super.onResume()
        lifecycleScope.launch { holder.model.recheck() }
    }
}
