// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
package org.coffeetalk.app

import android.content.Context
import android.media.AudioDeviceCallback
import android.media.AudioDeviceInfo
import android.media.AudioManager
import android.os.Build
import android.os.Handler
import android.os.Looper

/**
 * Routes microphone capture to a Bluetooth headset while connected (Android 12+), and detects
 * personal listening devices (headphones/headsets) for Headphones-only reply mode and voice barge-in.
 */
class HeadsetMicrophone(context: Context, private val onChange: () -> Unit) {
    private val audio = context.getSystemService(AudioManager::class.java)
    private var chosen: Int? = null
    private var active = false

    private val changes = object : AudioDeviceCallback() {
        override fun onAudioDevicesAdded(added: Array<out AudioDeviceInfo>) = choose()
        override fun onAudioDevicesRemoved(removed: Array<out AudioDeviceInfo>) = choose()
    }

    fun start() {
        if (!supported || active) return
        active = true
        audio.registerAudioDeviceCallback(changes, Handler(Looper.getMainLooper()))
    }

    fun stop() {
        if (!active) return
        active = false
        runCatching { audio.unregisterAudioDeviceCallback(changes) }
        if (chosen != null && Build.VERSION.SDK_INT >= 31) runCatching { audio.clearCommunicationDevice() }
        chosen = null
    }

    /** The active headset input device, for AudioRecord.setPreferredDevice(). */
    fun input(): AudioDeviceInfo? =
        if (chosen == null) null else audio.getDevices(AudioManager.GET_DEVICES_INPUTS).firstOrNull { it.type in headsets }

    private fun choose() {
        if (!active || Build.VERSION.SDK_INT < 31) return
        val headset = audio.availableCommunicationDevices.firstOrNull { it.type in headsets }
        if (headset?.id == chosen) return
        chosen = if (headset != null && runCatching { audio.setCommunicationDevice(headset) }.getOrDefault(false)) {
            headset.id
        } else {
            runCatching { audio.clearCommunicationDevice() }
            null
        }
        onChange()
    }

    companion object {
        val supported = Build.VERSION.SDK_INT >= 31
        private val headsets = buildSet {
            add(AudioDeviceInfo.TYPE_BLUETOOTH_SCO)
            if (Build.VERSION.SDK_INT >= 31) add(AudioDeviceInfo.TYPE_BLE_HEADSET)
        }
        private val personal = buildSet {
            addAll(headsets)
            add(AudioDeviceInfo.TYPE_BLUETOOTH_A2DP)
            add(AudioDeviceInfo.TYPE_WIRED_HEADPHONES)
            add(AudioDeviceInfo.TYPE_WIRED_HEADSET)
            add(AudioDeviceInfo.TYPE_USB_HEADSET)
            if (Build.VERSION.SDK_INT >= 29) add(AudioDeviceInfo.TYPE_HEARING_AID)
        }

        /** True when wired, USB, or Bluetooth headphones/headset are connected. */
        fun headphonesConnected(context: Context): Boolean = runCatching {
            context.getSystemService(AudioManager::class.java)
                .getDevices(AudioManager.GET_DEVICES_OUTPUTS)
                .any { it.type in personal }
        }.getOrDefault(false)
    }
}
