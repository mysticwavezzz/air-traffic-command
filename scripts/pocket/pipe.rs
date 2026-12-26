//! Speaks for another program over its pipes, with no server and no network.
//!
//! Requests come on stdin, one JSON object a line: `{"voice": "/a/voice.safetensors", "text": "Hello."}`.
//! Everything on stdout is a number of bytes, a little-endian u32, and as many bytes. Audio is
//! mono 16-bit samples at 24 kHz, sent as it is made. No bytes end an answer. The number
//! 0xffffffff comes before an error, which has a number and a text of its own and ends the answer
//! too. An empty answer is sent once at the start, when the model is ready.

use crate::model::{CpuBackend, TtsModel, VoiceState};
use anyhow::Result;
use std::collections::HashMap;
use std::io::{BufRead, Write};
use std::sync::atomic::AtomicBool;

#[derive(serde::Deserialize)]
struct Request {
    voice: String,
    text: String,
}

fn send(out: &mut (dyn Write + Send), bytes: &[u8]) -> std::io::Result<()> {
    out.write_all(&(bytes.len() as u32).to_le_bytes())?;
    out.write_all(bytes)?;
    out.flush()
}

pub fn run<Q: CpuBackend>(model: TtsModel<Q>) -> Result<()> {
    let mut out = std::io::stdout();
    let mut voices: HashMap<String, VoiceState<Q>> = HashMap::new();
    send(&mut out, &[])?;
    for line in std::io::stdin().lock().lines() {
        match speak(&model, &mut voices, &line?, &mut out) {
            Ok(()) => send(&mut out, &[])?,
            Err(e) => {
                out.write_all(&u32::MAX.to_le_bytes())?;
                send(&mut out, format!("{e:#}").as_bytes())?;
            }
        }
    }
    Ok(())
}

fn speak<Q: CpuBackend>(
    model: &TtsModel<Q>,
    voices: &mut HashMap<String, VoiceState<Q>>,
    line: &str,
    out: &mut (dyn Write + Send),
) -> Result<()> {
    let request: Request = serde_json::from_str(line)?;
    if !voices.contains_key(&request.voice) {
        let voice = model.get_state_for_audio_prompt(&request.voice, false)?;
        voices.insert(request.voice.clone(), voice);
    }
    if request.text.trim().is_empty() {
        return Ok(()); // only the voice was wanted
    }
    let mut on_chunk = |pcm: &[f32]| -> Result<()> {
        if pcm.is_empty() {
            return Ok(());
        }
        let bytes: Vec<u8> = pcm
            .iter()
            .flat_map(|v| ((v.clamp(-1.0, 1.0) * 32767.0) as i16).to_le_bytes())
            .collect();
        Ok(send(out, &bytes)?)
    };
    model.generate_audio_stream(
        &voices[&request.voice],
        &request.text,
        crate::defaults::MAX_TOKEN_PER_CHUNK,
        None,
        &AtomicBool::new(false),
        &mut on_chunk,
    )
}
