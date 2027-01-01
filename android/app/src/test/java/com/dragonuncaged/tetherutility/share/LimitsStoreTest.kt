package com.dragonuncaged.tetherutility.share

import android.content.SharedPreferences
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LimitsStoreTest {
    private val settings = MemorySettings()

    /** A new store each time, as the app, its button and its service have. */
    private fun store() = LimitsStore(settings)

    @Test
    fun `typing alone is not a start`() {
        for (text in listOf("1", "", "x")) store().typed(LimitsForm(text))
        assertFalse(store().hasStarted)
        store().save(LimitsForm())
        assertTrue(store().hasStarted)
        assertEquals(ShareLimits(null), store().load().limits())
    }

    @Test
    fun `what is typed after the first start counts for the next one`() {
        store().save(LimitsForm())
        store().typed(LimitsForm("1"))
        assertEquals(ShareLimits(1), store().load().limits())
        store().typed(LimitsForm(""))
        assertEquals(ShareLimits(null), store().load().limits())
        assertTrue(store().hasStarted)
    }

    @Test
    fun `a wrong value does not replace the stored one`() {
        store().save(LimitsForm("3"))
        for (wrong in listOf("0", "65", "3x", "-1")) {
            store().typed(LimitsForm(wrong))
            assertEquals(wrong, LimitsForm("3"), store().load())
        }
    }

    @Test
    fun `the limit that version 0_1_1 has stored means that it was started before`() {
        settings.edit().putString("devices", "2").apply()
        assertTrue(store().hasStarted)
        assertEquals(ShareLimits(2), store().load().limits())
        store().typed(LimitsForm("1"))
        assertEquals(ShareLimits(1), store().load().limits())
    }
}

/** Android's settings file, without the file. It has only texts. */
private class MemorySettings : SharedPreferences {
    private val values = HashMap<String, String?>()

    override fun contains(key: String) = key in values
    override fun getString(key: String, default: String?) = if (key in values) values[key] else default
    override fun getAll() = values
    override fun getStringSet(key: String, default: Set<String>?) = throw UnsupportedOperationException()
    override fun getInt(key: String, default: Int) = throw UnsupportedOperationException()
    override fun getLong(key: String, default: Long) = throw UnsupportedOperationException()
    override fun getFloat(key: String, default: Float) = throw UnsupportedOperationException()
    override fun getBoolean(key: String, default: Boolean) = throw UnsupportedOperationException()
    override fun registerOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener) = Unit
    override fun unregisterOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener) = Unit

    override fun edit() = object : SharedPreferences.Editor {
        private val changes = ArrayList<() -> Unit>()

        private fun change(what: () -> Unit) = apply { changes += what }
        override fun putString(key: String, value: String?) = change { values[key] = value }
        override fun remove(key: String) = change { values.remove(key) }
        override fun clear() = change { values.clear() }
        override fun putStringSet(key: String, value: Set<String>?) = throw UnsupportedOperationException()
        override fun putInt(key: String, value: Int) = throw UnsupportedOperationException()
        override fun putLong(key: String, value: Long) = throw UnsupportedOperationException()
        override fun putFloat(key: String, value: Float) = throw UnsupportedOperationException()
        override fun putBoolean(key: String, value: Boolean) = throw UnsupportedOperationException()
        override fun apply() = changes.forEach { it() }
        override fun commit() = true.also { apply() }
    }
}
