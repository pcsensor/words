"""Optional offline build step. Reads Kokoro-82M-v1.0-ONNX files in tmp/."""
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys
import numpy as np
import onnxruntime as ort

opt = ort.SessionOptions()
opt.intra_op_num_threads = 1
opt.inter_op_num_threads = 1
ort.disable_telemetry_events()
model = ort.InferenceSession("tmp/model_quantized.onnx", opt, providers=["CPUExecutionProvider"])
tokens = json.load(open("tmp/tokenizer.json"))["model"]["vocab"]
book = json.load(open("words.json"))
pronunciation = json.load(open("pronunciation.json"))

def phonemes(ipa, british):
    for a,b in [('eɪ','A'),('aɪ','I'),('ɔɪ','Y'),('aʊ','W'),('oʊ','O'),('əʊ','Q'),('r','ɹ'),('ɝ','ɜɹ'),('e','ɛ'),('tʃ','ʧ'),('dʒ','ʤ')]:
        ipa = ipa.replace(a,b)
    if not british:
        ipa = ipa.replace('ː','')
    ipa = re.sub(r'([ˈˌ])([^ɑɪɛiɔæaəʊʌuɚoeɜɒAIOQWY ˈˌ]+)',r'\2\1',ipa)
    return ' '.join(re.sub(r'([ɑɪɛiɔæaəʊʌuɚoeɜɒAIOQWY])',r'ˈ\1',p,count=1)
                    if 'ˈ' not in p and p not in ['əv','ɪn','fɚ','fəɹ','əz','ə','ði'] else p
                    for p in ipa.split()) + '.'

for accent,voice in [('us','af_heart'),('uk','bf_emma')]:
    styles = np.fromfile('tmp/'+voice+'.bin',dtype=np.float32).reshape(-1,256)
    folder=Path('web/audio')/accent
    folder.mkdir(parents=True, exist_ok=True)
    for index,w in enumerate(book[:int(sys.argv[1]) if len(sys.argv)>1 else None]):
        if len(sys.argv)>3 and index % int(sys.argv[3]) != int(sys.argv[2]): continue
        term=w['term']
        phrase=phonemes(pronunciation[term][accent],accent=='uk')
        if index%100==0: print(accent,index,term,phrase,flush=True)
        path=folder/f'{index+1}.mp3'
        key=Path('tmp')/f'{accent}-{index}.key'
        digest=hashlib.sha256((phrase+voice+'v2').encode()).hexdigest()
        if path.exists() and key.exists() and key.read_text()==digest: continue
        ids = [tokens[c] for c in phrase]
        pcm = model.run(None,dict(input_ids=np.array([[0,*ids,0]],np.int64),style=styles[len(ids)-1:len(ids)],speed=np.array([.9],np.float32)))[0].ravel()
        peak=np.max(np.abs(pcm))
        assert np.isfinite(peak) and peak>0.02,term
        active = np.flatnonzero(np.abs(pcm)>peak*.003)
        pcm=pcm[max(0,active[0]-1500):active[-1]+3000]
        audio=(pcm*(27000/peak)).astype('<i2')
        subprocess.run(['lame','--silent','-r','-s','24','-m','m','-b','48','-',str(path)],input=audio.tobytes(),check=True)
        key.write_text(digest)
