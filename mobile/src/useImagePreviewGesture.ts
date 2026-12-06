import { useEffect, useMemo, useRef } from 'react'
import { Animated, PanResponder, type GestureResponderEvent } from 'react-native'
import { imageDismissIntent, imagePan, imageZoom, shouldDismissImage } from './imagePreviewGesture'

type Size = { width: number; height: number }
type Options = { close: () => void; disabled: boolean; reduced: boolean; image: Size; viewport: Size }

export function useImagePreviewGesture(options: Options) {
  const current = useRef(options); current.current = options
  const offset = useRef(new Animated.Value(0)).current
  const zoom = useRef(new Animated.Value(1)).current
  const pan = useRef(new Animated.ValueXY()).current
  const position = useRef({ scale: 1, x: 0, y: 0 })
  const drag = useRef({ mode: 'idle', blocked: false, closing: false, x: 0, y: 0, scale: 1, panX: 0, panY: 0, distance: 1 })
  useEffect(() => () => { offset.stopAnimation(); zoom.stopAnimation(); pan.stopAnimation() }, [offset, zoom, pan])
  const responder = useMemo(() => {
    const stop = () => { offset.stopAnimation(); zoom.stopAnimation(); pan.stopAnimation() }
    const animate = (value: Animated.Value | Animated.ValueXY, toValue: number | { x: number; y: number }) => {
      if (current.current.reduced) { Animated.timing(value, { toValue, duration: 0, useNativeDriver: true }).start(); return }
      Animated.spring(value, { toValue, stiffness: 240, damping: 25, mass: .9, useNativeDriver: true }).start()
    }
    const constrain = (x: number, y: number, scale: number) => imagePan(x, y, scale, current.current.image, current.current.viewport)
    const finish = () => {
      const scale = Math.max(1, position.current.scale), p = constrain(position.current.x, position.current.y, scale)
      position.current = { scale, ...p }; drag.current.mode = 'idle'
      animate(offset, 0); animate(zoom, scale); animate(pan, p)
    }
    const start = (event: GestureResponderEvent) => {
      stop()
      const [a, b] = event.nativeEvent.touches
      if (!a) return
      drag.current = { ...drag.current, mode: b ? 'pinch' : position.current.scale > 1 ? 'pan' : 'dismiss',
        x: b ? (a.pageX + b.pageX) / 2 : a.pageX, y: b ? (a.pageY + b.pageY) / 2 : a.pageY,
        distance: b ? Math.max(1, Math.hypot(a.pageX - b.pageX, a.pageY - b.pageY)) : 1,
        scale: position.current.scale, panX: position.current.x, panY: position.current.y }
      if (b) offset.setValue(0)
    }
    return PanResponder.create({
      onStartShouldSetPanResponderCapture: event => {
        drag.current.blocked = current.current.disabled
        return !current.current.disabled && !drag.current.closing && event.nativeEvent.touches.length === 2
      },
      onMoveShouldSetPanResponderCapture: (_event, gesture) => {
        if (current.current.disabled || drag.current.closing) return false
        if (gesture.numberActiveTouches === 2) return true
        if (drag.current.blocked) return false
        if (position.current.scale > 1 && Math.hypot(gesture.dx, gesture.dy) > 4) return true
        const intent = imageDismissIntent(gesture)
        if (intent === 'ignore') drag.current.blocked = true
        return intent === 'drag'
      },
      onPanResponderGrant: start,
      onPanResponderStart: event => { if (event.nativeEvent.touches.length === 2) start(event) },
      onPanResponderMove: (event, gesture) => {
        const [a, b] = event.nativeEvent.touches, state = drag.current
        if (!a) return
        if (b) {
          if (state.mode !== 'pinch') { start(event); return }
          const scale = imageZoom(state.scale * Math.hypot(a.pageX - b.pageX, a.pageY - b.pageY) / state.distance)
          const midX = (a.pageX + b.pageX - current.current.viewport.width) / 2
          const midY = (a.pageY + b.pageY - current.current.viewport.height) / 2
          const x = midX - (state.x - current.current.viewport.width / 2 - state.panX) * scale / state.scale
          const y = midY - (state.y - current.current.viewport.height / 2 - state.panY) * scale / state.scale
          const p = constrain(x, y, scale)
          position.current = { scale, ...p }; zoom.setValue(scale); pan.setValue(p)
        } else if (state.mode === 'pinch') {
          start(event); drag.current.mode = 'pan' // Releasing one finger never turns a pinch into dismissal.
        } else if (state.mode === 'pan') {
          const p = constrain(state.panX + a.pageX - state.x, state.panY + a.pageY - state.y, position.current.scale)
          position.current = { ...position.current, ...p }; pan.setValue(p)
        } else if (state.mode === 'dismiss') offset.setValue(Math.max(0, gesture.dy))
      },
      onPanResponderRelease: (_event, gesture) => {
        if (drag.current.mode !== 'dismiss' || !shouldDismissImage(gesture.dy, gesture.vy, current.current.viewport.height)) { finish(); return }
        drag.current.closing = true
        Animated.timing(offset, { toValue: current.current.viewport.height, duration: current.current.reduced ? 0 : 180, useNativeDriver: true })
          .start(({ finished }) => { if (finished) current.current.close() })
      },
      onPanResponderTerminate: finish,
      onPanResponderTerminationRequest: () => false,
    })
  }, [offset, zoom, pan])
  const setScale = (value: number) => {
    const scale = Math.max(1, imageZoom(value)), p = imagePan(position.current.x, position.current.y, scale, current.current.image, current.current.viewport)
    position.current = { scale, ...p }; offset.setValue(0); zoom.setValue(scale); pan.setValue(p)
  }
  return { panHandlers: responder.panHandlers, offset, zoom, pan, setScale }
}
