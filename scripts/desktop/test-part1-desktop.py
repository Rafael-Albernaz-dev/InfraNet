#!/usr/bin/python3
"""Owned real Wails journey; no browser bridge/seed or human account/state."""
from fixture_io import FixtureOutput
import native_physical
from pathlib import Path
import hashlib,importlib.util,json,os,secrets,sqlite3,subprocess,tempfile,time
ROOT=Path(__file__).resolve().parents[2]
OUT=Path(os.environ.get('INFRADESKTOP_EVIDENCE_DIR',str(ROOT/'build/part1-native'/time.strftime('%Y%m%dT%H%M%S')))).resolve()
OUT.mkdir(parents=True,exist_ok=True)
spec=importlib.util.spec_from_file_location('native',ROOT/'scripts/desktop/test-desktop.py');native=importlib.util.module_from_spec(spec);spec.loader.exec_module(native)
native.DESKTOP_OUTPUT=OUT/'runtime-icon'
sha=lambda p:hashlib.sha256(Path(p).read_bytes()).hexdigest()

def main():
 os.umask(0o077);all_runs=[]
 for theme,family in [('light','v6'),('dark','v7')]:
  root=Path(tempfile.mkdtemp(prefix='id-jornada-native-'+theme+'-'))
  for directory in ('runtime','state','client'):(root/directory).mkdir(mode=0o700)
  (root/'OWNED-JORNADA-TEST').write_text('Only this synthetic root may be inspected by this harness.\n')
  key=root/'test-master';key.write_bytes(secrets.token_bytes(32));key.chmod(0o600)
  peer=None;daemon=None;ui=None;app=None;safe_capture=False;steps=[];captures=[];passed=False
  record={'root':str(root),'theme':theme,'family':family,'viewport':[720,600],'steps':steps,'captures':captures,'scope':'real optimized Wails; separate explicit-test-provider daemon; isolated Unix/SQLite/cofre/SSH loopback; no firmware/human acceptance','status':'RUNNING'}
  def flush():
   (OUT/(theme+'-journey.json')).write_text(json.dumps(record,indent=2)+'\n')
  def step(name,**data):
   steps.append({'step':name,**data});print(theme+': '+name,flush=True);flush()
  try:
   peer=subprocess.Popen([str(ROOT/'build/bin/part1-ssh-fixture'),'--family',family,'--mode','interfaces'],stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
   record['fixture_pid']=peer.pid
   peer_output=FixtureOutput(peer);fixture=peer_output.json_line('readiness');assert fixture['scope']=='isolated loopback fixture';record['fixture']={k:v for k,v in fixture.items()}
   argv=[str(ROOT/'build/bin/infradesktopd-part1-test'),'--runtime',str(root/'runtime'),'--state',str(root/'state')]
   env=dict(os.environ,INFRADESKTOP_DEV_VAULT_KEY=str(key));env.pop('CREDENTIALS_DIRECTORY',None)
   daemon=subprocess.Popen(argv,env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True);record['daemon_argv']=argv;record['daemon_pid']=daemon.pid
   native.wait_for('owned daemon socket',lambda:(root/'runtime/service.sock').exists())
   ui,app=native.open_ui(root/'runtime',root/'client',owned_home=root/'home');record['ui_pid']=ui.pid;native.configure_window(ui,720,600)
   def norm(value):return ' '.join(value.replace('\ufffc','').split())
   def ntext(n):
    txt=n.get_name() or ''
    if not txt and 'Text' in n.get_interfaces():
     try:txt=native.Atspi.Text.get_text(n,0,-1) or ''
     except native.GLib.Error:pass
    return norm(txt)
   def node(name,roles=('push button','toggle button','combo box','menu item','page tab')):
    return next((n for n in native.nodes(app) if ntext(n)==norm(name) and n.get_role_name() in roles),None)
   def text(value):
    def observed():app.clear_cache();return norm(value) in norm(native.contents(app))
    return native.wait_for(value,observed)
   def click(name):
    target=native.wait_for('control '+name,lambda:(app.clear_cache(),node(name))[1]);native.Atspi.Component.scroll_to(target,native.Atspi.ScrollType.ANYWHERE);assert target.get_action_iface().do_action(0)
   def field(name,value):native.type_field(ui,app,name,value)
   def exact(name):
    for n in native.nodes(app):
     if ntext(n)==norm(name):return n
    return None
   def bounds(n):
    r=native.Atspi.Component.get_extents(n,native.Atspi.CoordType.WINDOW);return {'x':r.x,'y':r.y,'width':r.width,'height':r.height}
   def capture(name,focus_name=None):
    assert safe_capture and app.get_process_id()==ui.pid
    target=OUT/(name+'-'+theme+'-720.png');previous=[None];current=[None]
    def stable():
     current[0]=native.capture(ui,target,preserve_focus=True);h=sha(target);done=h==previous[0];previous[0]=h;return done
    native.wait_for('stable native paint '+name,stable)
    r={**current[0],'sha256':sha(target),'theme':theme,'viewport':[720,600],'runtime':'Wails GTK/WebKit X11; measured owned client surface','browser_geometry':'NOT USED'}
    if focus_name:
     focused=native.wait_for('focused '+focus_name,lambda:next((n for n in native.nodes(app) if n.get_name()==focus_name and n.get_state_set().contains(native.Atspi.StateType.FOCUSED)),None));r['native_focus']={'name':focus_name,'role':focused.get_role_name(),'bounds':bounds(focused)}
    captures.append(r);flush()
   account='native-'+theme;password='isolated native password'
   click('Criar conta');field('Usuário',account);field('Senha',password);field('Confirmar senha',password);click('Criar conta local');text('Guardei meu código');click('Guardei meu código');text('Entrar');field('Senha',password);click('Entrar');text('Empresas');safe_capture=True
   def account_row():
    with sqlite3.connect(root/'state/infradesktop.db') as db:return db.execute('select profile,theme from account').fetchone()
   if theme=='dark':
    click('Escuro');native.wait_for('persisted account theme dark',lambda:account_row()[1]=='dark')
   assert account_row()[1]==theme
   step('real local account/login/recovery acknowledgement',theme_persisted=theme,one_time_code_captured=False)
   click('Criar empresa');company_name='Native '+theme+' company';field('Nome da empresa',company_name)
   dlg=native.wait_for('new company dialog',lambda:native.find(app,'dialog','Nova empresa'))
   submit_co=native.wait_for('create company submit',lambda:native.find(dlg,'push button','Criar empresa'))
   assert submit_co.get_action_iface().do_action(0)
   native.wait_for('company created',lambda:company_name in native.contents(app) and not native.find(app,'dialog','Nova empresa'))
   def company_row():
    app.clear_cache()
    for n in native.nodes(app):
     if n.get_role_name()=='table cell' and ntext(n).startswith(company_name):
      return n.get_parent() or n
    return None
   row=native.wait_for('company row',company_row);native.type_label_x11(ui,row,'',activate=True);text('Visão geral')
   profile=native.wait_for('selected company',lambda:account_row()[0]);company_db=root/f'state/companies/{profile}.db';assert company_db.is_file()
   def navigate(name):
    def find_nav():
     app.clear_cache()
     for n in native.nodes(app):
      if n.get_role_name() in ('link','push button','toggle button') and ntext(n).rstrip(' ▸▾')==norm(name):return n
     return None
    target=native.wait_for('nav '+name,find_nav);assert target.get_action_iface().do_action(0)
   def open_device_row(name):
    def find_row():
     app.clear_cache()
     for n in native.nodes(app):
      if n.get_role_name() in ('table cell','push button','link') and (ntext(n)==norm(name) or ntext(n).startswith(norm(name)+' ')):
       return n.get_parent() if n.get_role_name()=='table cell' else n
     return None
    target=native.wait_for('device row '+name,find_row)
    native.Atspi.Component.scroll_to(target,native.Atspi.ScrollType.ANYWHERE)
    native.type_label_x11(ui,target,'',activate=True)
   def select_option(label,option_text,end_key=False):
    def find_combo():
     app.clear_cache()
     for n in native.nodes(app):
      if n.get_role_name()=='combo box' and (ntext(n)==norm(label) or ntext(n).startswith(norm(label)+' ')):return n
     return None
    combo=native.wait_for('select '+label,find_combo)
    native.Atspi.Component.scroll_to(combo,native.Atspi.ScrollType.ANYWHERE)
    assert native.Atspi.Component.grab_focus(combo)
    native.wait_for('focus '+label,lambda:combo.get_state_set().contains(native.Atspi.StateType.FOCUSED))
    if end_key:
     native_physical.key(native,ui,combo,0xff57)
     return
    def items():
     app.clear_cache()
     return [n for n in native.nodes(combo) if n.get_role_name()=='menu item' and n.get_state_set().contains(native.Atspi.StateType.SELECTABLE)]
    def selected_text():
     for it in items():
      st=it.get_state_set()
      if st.contains(native.Atspi.StateType.SELECTED) or st.contains(native.Atspi.StateType.CHECKED):return ntext(it)
     return ''
    want=norm(option_text)
    def find_opts():
     xs=items()
     return xs if any(ntext(x)==want for x in xs) else None
    opts=native.wait_for('option '+option_text,find_opts)
    names=[ntext(x) for x in opts]
    want_i=names.index(want)
    for _ in range(len(names)+4):
     cur=selected_text()
     if cur==want:return
     cur_i=names.index(cur) if cur in names else 0
     native_physical.key(native,ui,combo,0xff54 if want_i>cur_i else 0xff52)
     native.wait_for('option step '+label,lambda prev=cur:selected_text()!=prev,budget=3)
    assert selected_text()==want,(label,option_text,selected_text(),names)
   navigate('Equipamentos');text('Nenhum equipamento cadastrado');capture('empty')
   click('Adicionar equipamento');field('IP de gerenciamento','127.0.0.1')
   port=native.wait_for('SSH port field',lambda:node('Porta SSH',('spin button','spinbutton','entry')));native.type_label_x11(ui,port,str(fixture['port']))
   select_option('Papel do equipamento','Concentrador')
   select_option('Credencial de consulta','Informar usuário e senha',end_key=True)
   field('Usuário','reader');capture('device-form')
   safe_capture=False;field('Senha','local-fixture-only');click('Salvar');safe_capture=True
   def device():
    with sqlite3.connect(company_db) as db:
     rows=db.execute('select id,name,credential_id,revision,active,fingerprint,observation,trust_acceptance,last_attempt,role from devices').fetchall()
     return rows[0] if len(rows)==1 else None
   def reading_after(previous=None):
    d=device()
    if not d or not d[6]:return None
    r=json.loads(d[6]);return r if r['observed_at']!=previous else None
   saved=native.wait_for('durable enrolled device',device);device_id=saved[0];assert saved[2]
   first=native.wait_for('persisted first-contact SSH summary',reading_after,budget=20)
   assert first['family']==family and first['identity']=='Fixture router'
   d=device();router_name=first['identity'];assert d[1] in (router_name,'127.0.0.1')
   trust=json.loads(d[7]);assert d[5]==fixture['fingerprint'] and trust['mode']=='automatic-tofu' and trust['address']=='127.0.0.1' and trust['port']==fixture['port'] and trust['company_id']==profile
   step('save leads to automatic TOFU and first-contact summary',one_saved_device=True,credential_linked=True,trust_mode=trust['mode'])
   click('Ver na lista')
   text(router_name);open_device_row(router_name)
   text('Resumo');text('Fixture router');capture('summary')
   click('Atualizar');second=native.wait_for('new persisted reading timestamp',lambda:reading_after(first['observed_at']),budget=20);capture('refresh')
   assert device()[0]==device_id and json.loads(device()[8])['state']=='SUCCEEDED'
   assert second['family']==family and second['identity']=='Fixture router' and len(second['interfaces'])==128
   part=second['interface_part'];assert part['status']=='limited' and part['counts_known'] and part['eligible']==129 and part['dynamic']==4096 and part['total']==4225
   step('one deliberate refresh retains identity and publishes full reading',device_id=device_id,first_observed_at=first['observed_at'],second_observed_at=second['observed_at'])
   click('Interfaces');text('ether1');capture('interfaces-page1')
   click('Próxima')
   text('Página 2 de 3');text('ether51');capture('interfaces-page2')
   cell=native.wait_for('ether51 cell',lambda:exact('ether51'))
   native.Atspi.Component.scroll_to(node('Interfaces'),native.Atspi.ScrollType.TOP_EDGE)
   b=native.wait_for('ether51 cell visible',lambda:next((bb for bb in [bounds(cell)] if bb['y']>=40 and bb['y']+bb['height']<=600),None))
   step('full result and honest interface scope/pagination',family=family,static_available=128,eligible=129,dynamic_excluded=4096,first_page2_row='ether51',first_page2_row_native_bounds=b)
   click('Acesso')
   for active,role_label,db_role in [(True,'Roteador de borda','other'),(False,'Concentrador','concentrator')]:
    if not active:
     click('Desativar');native.wait_for('deactivated',lambda:device()[4]==0)
    before=device();click('Editar equipamento');text('Salvar equipamento')
    select_option('Papel do equipamento',role_label);capture('edit-form-'+str(active))
    click('Salvar equipamento');native.wait_for('edit dialog closed',lambda:native.find(app,'dialog','Editar equipamento') is None)
    native.wait_for('edited revision persisted',lambda:device()[3]==before[3]+1)
    after=device();assert bool(after[4])==active and after[3]==before[3]+1 and after[9]==db_role
    assert after[0]==before[0] and after[1]==before[1] and after[2]==before[2] and after[5:9]==before[5:9]
    text(role_label);text(router_name);capture('edit-saved-'+str(active))
    step('edit preserves active state and last reading; no implicit SSH',active=active,role=role_label,revision_before=before[3],revision_after=after[3])
   click('Reativar');native.wait_for('reactivated',lambda:device()[4]==1)
   # H01: physical input on the owned Wails window, independent of browser proofs.
   def focused(target,why):
    native.wait_for(why,lambda:target.get_state_set().contains(native.Atspi.StateType.FOCUSED))
    step(why,accessible_name=target.get_name(),role=target.get_role_name(),bounds=bounds(target))
   def key(target,symbol,shift=False):
    focused(target,'physical key starting focus')
    native_physical.key(native,ui,target,symbol,shift)
    step('physical XTest key',symbol=hex(symbol),shift=shift,source=target.get_name())
   opener=native.wait_for('exact form opener Editar equipamento',lambda:node('Editar equipamento'))
   native.type_label_x11(ui,opener,'',activate=True)
   panel=native.wait_for('exact form Editar equipamento',lambda:native.find(app,'dialog','Editar equipamento'))
   def panel_button(name):
    return next((n for n in native.nodes(panel) if n.get_role_name()=='push button' and ntext(n)==name),None)
   close=native.wait_for('dialog X',lambda:panel_button('Fechar painel'))
   focused(close,'form initial X focus')
   save=native.wait_for('current submit Salvar equipamento',lambda:panel_button('Salvar equipamento'))
   key(close,0xff09,shift=True)
   focused(save,'ShiftTab wraps X to Salvar equipamento')
   def visible(target):
    b=bounds(target)
    return b if b['width']>0 and b['height']>0 and b['x']>=0 and b['y']>=0 and b['x']+b['width']<=720 and b['y']+b['height']<=600 else None
   save_bounds=native.wait_for('native submit reachable after scroll',lambda:visible(save))
   capture('h01-edit-scroll',focus_name='Salvar equipamento')
   key(save,0xff09);focused(close,'Tab wraps submit to exact X')
   close_bounds=native.wait_for('X reachable after wrap',lambda:visible(close))
   assert close_bounds['width']>=24 and close_bounds['height']>=24
   capture('h01-edit-top',focus_name='Fechar painel')
   key(close,0xff1b)
   native.wait_for('Escape closes exact form',lambda:native.find(app,'dialog','Editar equipamento') is None)
   focused(opener,'form Escape returns exact opener')
   native.type_label_x11(ui,opener,'',activate=True)
   panel=native.wait_for('reopened exact form',lambda:native.find(app,'dialog','Editar equipamento'))
   close=native.wait_for('reopened X',lambda:panel_button('Fechar painel'))
   focused(close,'reopened form initial X focus');assert visible(close)
   screen=native.Atspi.Component.get_extents(close,native.Atspi.CoordType.SCREEN)
   center=native_physical.pointer(native,ui,app,close)
   native.wait_for('physical X click closes exact form',lambda:native.find(app,'dialog','Editar equipamento') is None)
   focused(opener,'physical X click returns exact opener')
   step('H01 form physical proof',dialog='Editar equipamento',submit='Salvar equipamento',save_after_scroll=save_bounds,close_after_wrap=close_bounds,screen_bounds={'x':screen.x,'y':screen.y,'width':screen.width,'height':screen.height},XTest_click_center=center,password_typed=False)
   if node('Lista',('link',)):navigate('Lista')
   else:navigate('Equipamentos')
   text(router_name);open_device_row(router_name)
   text('Resumo');text('Fixture router');assert device()[0]==device_id and json.loads(device()[6])['observed_at']==second['observed_at'];capture('reopen')
   step('reopen uses same device and persisted reading',device_id=device_id,observed_at=second['observed_at'])
   native.close_window(ui,app);ui=None
   native.lifecycle.stop(daemon);daemon=None;assert not (root/'runtime/service.sock').exists()
   stats=peer_output.finish();assert stats['authentications']==1 and stats['commands']>=5 and stats['ping_requests']==0,stats
   record['fixture_final_counters']=stats;record['status']='PASS';passed=True
   step('owned runtime cleanup',ui_closed=True,daemon_stopped=True,socket_absent=True,fixture_exit=peer.returncode,authentications=stats['authentications'])
  except BaseException:
   record['status']='FAIL'
   if ui and ui.poll() is None and safe_capture:
    native.capture(ui,OUT/('failure-'+theme+'.png'),preserve_focus=True)
   raise
  finally:
   cleanup_errors=[]
   for name,process in [('ui',ui),('daemon',daemon),('fixture',peer)]:
    if process is None:continue
    try:
     if name=='ui':native.terminate_ui(process)
     elif name=='daemon':native.lifecycle.stop(process)
     elif process.poll() is None:process.terminate();process.wait(timeout=5)
    except BaseException as error:
     cleanup_errors.append(name+': '+type(error).__name__)
     if process.poll() is None:
      try:process.kill();process.wait(timeout=5)
      except BaseException as forced:cleanup_errors.append(name+' forced: '+type(forced).__name__)
   record['cleanup_errors']=cleanup_errors
   record['processes_alive_after_cleanup']={str(pid):Path('/proc',str(pid)).exists() for pid in [record.get('ui_pid'),record.get('daemon_pid'),record.get('fixture_pid')] if pid}
   record['socket_present_after_cleanup']=(root/'runtime/service.sock').exists()
   if cleanup_errors or any(record['processes_alive_after_cleanup'].values()) or record['socket_present_after_cleanup']:
    record['status']='FAIL';passed=False
   record['binaries']={name:sha(ROOT/'build/bin'/name) for name in ['infradesktop','infradesktopd','infradesktopd-part1-test','part1-ssh-fixture']}
   flush();all_runs.append(record)
   (OUT/'journey.json').write_text(json.dumps({'runs':all_runs,'status':'PASS' if len(all_runs)==2 and all(r['status']=='PASS' for r in all_runs) else 'INCOMPLETE','human_acceptance':'NOT RUN','firmware_homologation':'NOT RUN'},indent=2)+'\n')
   assert not cleanup_errors and not any(record['processes_alive_after_cleanup'].values()) and not record['socket_present_after_cleanup'],'owned process cleanup failed'
  assert passed
 print('Real Wails operational journey PASS: light/dark720, SSH loopback, immutable human state; no firmware acceptance.')
if __name__=='__main__':main()
