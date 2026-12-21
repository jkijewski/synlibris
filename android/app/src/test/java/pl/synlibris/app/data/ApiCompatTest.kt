package pl.synlibris.app.data

import org.junit.Assert.assertEquals
import org.junit.Test

/** APP-080: the app and the NAS agree on the API version, or say who must update. */
class ApiCompatTest {
    private fun nas(api: String, oldest: String) = VersionInfo(apiVersion = api, oldestCompatible = oldest)

    @Test fun sameVersionIsFine() = assertEquals(ApiCompat.Result.OK, ApiCompat.check("1.12", nas("1.12", "1.0")))

    @Test fun newerNasMinorIsFine() = assertEquals(ApiCompat.Result.OK, ApiCompat.check("1.12", nas("1.14", "1.0")))

    @Test fun olderNasMinorAsksForNasUpdate() = assertEquals(ApiCompat.Result.UPDATE_NAS, ApiCompat.check("1.12", nas("1.11", "1.0")))

    @Test fun nasThatDroppedThisAppAsksForAppUpdate() = assertEquals(ApiCompat.Result.UPDATE_APP, ApiCompat.check("1.12", nas("1.20", "1.13")))

    @Test fun newerNasMajorStillServingThisApp() = assertEquals(ApiCompat.Result.OK, ApiCompat.check("1.12", nas("2.0", "1.10")))

    @Test fun newerNasMajorNotServingThisApp() = assertEquals(ApiCompat.Result.UPDATE_APP, ApiCompat.check("1.12", nas("2.0", "2.0")))

    @Test fun olderNasMajor() = assertEquals(ApiCompat.Result.UPDATE_NAS, ApiCompat.check("2.0", nas("1.14", "1.0")))

    @Test fun garbageCountsAsZero() = assertEquals(ApiCompat.Result.UPDATE_NAS, ApiCompat.check("1.12", nas("x", "y")))
}
